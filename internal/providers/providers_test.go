package providers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
func reply(code int, json string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(json))}
}

func registry(t *testing.T) *Registry {
	t.Helper()
	for _, p := range []string{"TMDB", "OPENLIBRARY", "IGDB"} {
		t.Setenv("SHELF_ENABLE_"+p, "false")
	}
	r, err := NewFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	// Any unexpected network call immediately fails; tests never call live services.
	r.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("unexpected request to %s", req.URL.Hostname())
	})
	return r
}

func TestDisabledAndInvalidReferences(t *testing.T) {
	r := registry(t)
	ctx := context.Background()
	rows, out := r.Search(ctx, "Loom", "all")
	if len(rows) != 0 || len(out) != 3 {
		t.Fatal(rows, out)
	}
	for _, o := range out {
		if o.Outcome != "disabled" {
			t.Fatal(o)
		}
	}
	tests := []struct {
		ref  Reference
		kind string
		want error
	}{
		{Reference{"tmdb", "movie", "17"}, "movie", ErrDisabled},
		{Reference{"tmdb", "movie", "17"}, "series", ErrInvalid},
		{Reference{"openlibrary", "work", "OL17M"}, "book", ErrInvalid},
		{Reference{"openlibrary", "work", "OL17W"}, "book", ErrDisabled},
		{Reference{"igdb", "game", "17/extra"}, "game", ErrInvalid},
		{Reference{"unknown", "movie", "17"}, "movie", ErrInvalid},
	}
	for _, test := range tests {
		if _, err := r.Resolve(ctx, test.ref, test.kind); !errors.Is(err, test.want) {
			t.Errorf("%+v: %v", test, err)
		}
	}
}

func TestEnabledConfigurationRequiresCredentials(t *testing.T) {
	r := registry(t)
	if r.Enabled("tmdb") {
		t.Fatal("enabled by default")
	}
	t.Setenv("SHELF_ENABLE_TMDB", "true")
	t.Setenv("TMDB_TOKEN", "")
	if _, err := NewFromEnv(); err == nil {
		t.Fatal("missing token accepted")
	}
	t.Setenv("TMDB_TOKEN", "test-only")
	r, err := NewFromEnv()
	if err != nil || !r.Enabled("tmdb") {
		t.Fatal(err)
	}
}

func TestConcurrentSourcesKeepHealthyResults(t *testing.T) {
	r := registry(t)
	r.enabled = map[string]bool{"tmdb": true, "openlibrary": true, "igdb": true}
	r.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/3/search/movie":
			return reply(200, `{"results":[{"id":17,"title":"Loom","release_date":"2014-04-01"},{"id":17,"title":"duplicate"}]}`), nil
		case "/3/search/tv":
			return reply(200, `{"results":[{"id":17,"name":"Loom","first_air_date":"2022-06-01"}]}`), nil
		case "/search.json":
			return reply(200, `{"docs":[{"key":"/works/OL17W","title":"Paper Loom","author_name":["Mira Pell"],"first_publish_year":2017},{"key":"OL9M","title":"edition"}]}`), nil
		case "/oauth2/token":
			return reply(503, ""), nil
		default:
			return nil, errors.New("unexpected upstream route")
		}
	})
	rows, out := r.Search(context.Background(), "loom", "")
	if len(rows) != 3 || len(out) != 3 || out[2] != (Outcome{"igdb", "unavailable"}) {
		t.Fatal(rows, out)
	}
	if rows[0].Kind != "movie" || rows[0].Year != 2014 || rows[1].Kind != "series" || rows[1].Reference.Namespace != "tv" || rows[2].Creator != "Mira Pell" {
		t.Fatal(rows)
	}
}

func TestResolveValidatesReturnedID(t *testing.T) {
	r := registry(t)
	r.enabled["tmdb"] = true
	r.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/3/movie/17" {
			return nil, errors.New("unexpected detail route")
		}
		return reply(200, `{"id":18,"title":"Other Loom"}`), nil
	})
	_, err := r.Resolve(context.Background(), Reference{"tmdb", "movie", "17"}, "movie")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestCoalescesConcurrentLookupsAndRespectsRetryAfter(t *testing.T) {
	r := registry(t)
	r.enabled["openlibrary"] = true
	var count atomic.Int32
	started := make(chan struct{})
	proceed := make(chan struct{})
	var once sync.Once
	r.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		count.Add(1)
		once.Do(func() { close(started) })
		<-proceed
		resp := reply(429, "")
		resp.Header.Set("Retry-After", "60")
		return resp, nil
	})
	lookup := func() error {
		_, err := r.Resolve(context.Background(), Reference{"openlibrary", "work", "OL17W"}, "book")
		return err
	}
	done := make(chan error, 2)
	go func() { done <- lookup() }()
	<-started
	go func() { done <- lookup() }()
	close(proceed)
	for i := 0; i < 2; i++ {
		if err := <-done; !errors.Is(err, ErrUnavailable) {
			t.Fatal(err)
		}
	}
	if err := lookup(); !errors.Is(err, ErrUnavailable) || count.Load() != 1 {
		t.Fatal(err, count.Load())
	}
}

func TestIGDBTokenAndEscapedQuery(t *testing.T) {
	r := registry(t)
	r.enabled["igdb"] = true
	r.clientID = "local-id"
	r.secret = "local-secret"
	var tokens atomic.Int32
	r.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Hostname() {
		case "id.twitch.tv":
			if err := req.ParseForm(); err != nil || req.PostForm.Get("client_secret") != r.secret {
				return nil, errors.New("invalid token exchange")
			}
			tokens.Add(1)
			return reply(200, `{"access_token":"test-token","expires_in":3600}`), nil
		case "api.igdb.com":
			if req.Header.Get("Authorization") != "Bearer test-token" || req.Header.Get("Client-ID") != r.clientID {
				return nil, errors.New("missing credentials")
			}
			body, _ := io.ReadAll(req.Body)
			if !strings.HasPrefix(string(body), `search "Loom \"A\"";`) && !strings.HasPrefix(string(body), "where id = 17;") {
				return nil, fmt.Errorf("unexpected query: %s", body)
			}
			return reply(200, `[{"id":17,"name":"Loom A","platforms":[{"name":"Test Deck"}],"first_release_date":1704067200}]`), nil
		}
		return nil, errors.New("unexpected upstream host")
	})
	rows, _ := r.Search(context.Background(), `Loom "A"`, "game")
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	resolved, err := r.Resolve(context.Background(), rows[0].Reference, "game")
	if err != nil || tokens.Load() != 1 || resolved.Year != 2024 || resolved.Platform != "Test Deck" {
		t.Fatal(resolved, tokens.Load(), err)
	}
}

func TestSlowSourceRespectsCallerDeadline(t *testing.T) {
	r := registry(t)
	r.enabled["openlibrary"] = true
	r.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	start := time.Now()
	rows, out := r.Search(ctx, "Loom", "book")
	if time.Since(start) > 500*time.Millisecond || len(rows) != 0 || len(out) != 1 || out[0].Outcome != "unavailable" {
		t.Fatal(rows, out)
	}
}
