// Package providers resolves server-owned catalog references against a fixed set
// of upstream endpoints. Live sources are opt-in and have no persistent cache.
package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalid     = errors.New("invalid provider reference or query")
	ErrDisabled    = errors.New("provider disabled")
	ErrUnavailable = errors.New("provider unavailable")
)

type Reference struct {
	Provider   string `json:"provider"`
	Namespace  string `json:"namespace"`
	ExternalID string `json:"externalId"`
}

type Title struct {
	Reference Reference `json:"reference"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Creator   string    `json:"creator,omitempty"`
	Platform  string    `json:"platform,omitempty"`
	SourceURL string    `json:"sourceUrl,omitempty"`
	Year      int       `json:"year,omitempty"`
}

type Outcome struct {
	Provider string `json:"provider"`
	Outcome  string `json:"outcome"`
}

type group struct{ provider, namespace, kind string }

var groups = []group{{"tmdb", "movie", "movie"}, {"tmdb", "tv", "series"}, {"openlibrary", "work", "book"}, {"igdb", "game", "game"}}
var workID = regexp.MustCompile("^OL[1-9][0-9]{0,17}W$")

type response struct {
	titles []Title
	err    error
}
type pending struct {
	done     chan struct{}
	response response
}
type callKey struct {
	source     group
	search, id string
}

type Registry struct {
	client                                 *http.Client
	enabled                                map[string]bool
	tmdbToken, userAgent, clientID, secret string
	db                                     *pgxpool.Pool
	mu                                     sync.Mutex
	calls                                  map[callKey]*pending
	next                                   map[string]time.Time
	tokenMu                                sync.Mutex
	token                                  string
	expires                                time.Time
}

// NewFromEnv reads the operator's explicit enable decisions. Credentials alone
// do not enable a source. Configure only after completing docs/provider-policy.md.
func NewFromEnv() (*Registry, error) {
	r := &Registry{
		client:  &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		enabled: make(map[string]bool), calls: make(map[callKey]*pending), next: make(map[string]time.Time),
		tmdbToken: os.Getenv("TMDB_TOKEN"), userAgent: os.Getenv("OPENLIBRARY_USER_AGENT"),
		clientID: os.Getenv("TWITCH_CLIENT_ID"), secret: os.Getenv("TWITCH_CLIENT_SECRET"),
	}
	for _, p := range []string{"tmdb", "openlibrary", "igdb"} {
		key := "SHELF_ENABLE_" + strings.ToUpper(p)
		if flag := os.Getenv(key); flag != "" {
			enabled, err := strconv.ParseBool(flag)
			if err != nil {
				return nil, fmt.Errorf("%s must be a boolean", key)
			}
			r.enabled[p] = enabled
		}
	}
	if r.enabled["tmdb"] && r.tmdbToken == "" {
		return nil, errors.New("enabled TMDB needs TMDB_TOKEN")
	}
	if r.enabled["openlibrary"] && (!strings.Contains(r.userAgent, "@") || strings.ContainsAny(r.userAgent, "\r\n")) {
		return nil, errors.New("enabled Open Library needs OPENLIBRARY_USER_AGENT with a contact email")
	}
	if r.enabled["igdb"] && (r.clientID == "" || r.secret == "") {
		return nil, errors.New("enabled IGDB needs TWITCH_CLIENT_ID and TWITCH_CLIENT_SECRET")
	}
	return r, nil
}

// UsePostgres shares the request schedule and Retry-After delays across replicas.
// Call during startup, before the first request.
func (r *Registry) UsePostgres(pool *pgxpool.Pool) { r.db = pool }

// Enabled reports the explicit enable decision for a live metadata source.
func (r *Registry) Enabled(provider string) bool { return r.enabled[provider] }

// Search interleaves independent result sets in stable rank order. TMDB reports
// unavailable if either requested namespace failed, while retaining healthy rows.
func (r *Registry) Search(ctx context.Context, q, kind string) ([]Title, []Outcome) {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	q = strings.TrimSpace(q)
	type batch struct {
		items  []Title
		status string
	}
	batches := make([]batch, len(groups))
	var wg sync.WaitGroup
	for i, g := range groups {
		if kind != "" && kind != "all" && kind != g.kind {
			continue
		}
		if !r.enabled[g.provider] {
			batches[i].status = "disabled"
			continue
		}
		if n := utf8.RuneCountInString(q); n < 2 || n > 120 {
			batches[i].status = "unavailable"
			continue
		}
		wg.Add(1)
		go func(i int, g group) {
			defer wg.Done()
			items, err := r.call(ctx, callKey{source: g, search: q})
			status := "ok"
			if err != nil {
				status = "unavailable"
			}
			batches[i] = batch{items, status}
		}(i, g)
	}
	wg.Wait()
	outcomes := []Outcome{}
	indices := map[string]int{}
	for i, b := range batches {
		if b.status == "" {
			continue
		}
		p := groups[i].provider
		if idx, ok := indices[p]; ok {
			if b.status == "unavailable" {
				outcomes[idx].Outcome = b.status
			}
			continue
		}
		indices[p] = len(outcomes)
		outcomes = append(outcomes, Outcome{p, b.status})
	}
	items := []Title{}
	for rank := 0; rank < 5; rank++ {
		for _, b := range batches {
			if rank < len(b.items) {
				items = append(items, b.items[rank])
			}
		}
	}
	return items, outcomes
}

func (r *Registry) Resolve(ctx context.Context, ref Reference, kind string) (Title, error) {
	for _, g := range groups {
		if g.provider != ref.Provider || g.kind != kind || g.namespace != ref.Namespace {
			continue
		}
		if !validID(g, ref.ExternalID) {
			return Title{}, ErrInvalid
		}
		if !r.enabled[g.provider] {
			return Title{}, ErrDisabled
		}
		items, err := r.call(ctx, callKey{source: g, id: ref.ExternalID})
		if err != nil {
			return Title{}, err
		}
		for _, t := range items {
			if t.Reference == ref {
				return t, nil
			}
		}
		return Title{}, ErrUnavailable
	}
	return Title{}, ErrInvalid
}

func validID(g group, id string) bool {
	if g.provider == "openlibrary" {
		return workID.MatchString(id)
	}
	n, err := strconv.ParseUint(id, 10, 63)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == id
}

func (r *Registry) call(ctx context.Context, k callKey) ([]Title, error) {
	r.mu.Lock()
	p := r.calls[k]
	if p == nil {
		p = &pending{done: make(chan struct{})}
		r.calls[k] = p
		go func() {
			// An abandoned browser request must not cancel another caller's lookup.
			worker, cancel := context.WithTimeout(context.WithoutCancel(ctx), 1350*time.Millisecond)
			defer cancel()
			titles, err := r.lookup(worker, k)
			r.mu.Lock()
			defer r.mu.Unlock()
			p.response = response{titles, err}
			delete(r.calls, k)
			close(p.done)
		}()
	}
	r.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ErrUnavailable
	case <-p.done:
		return p.response.titles, p.response.err
	}
}
