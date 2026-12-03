package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"shelf/internal/providers"
	"shelf/internal/store"
)

var catalogKinds = []string{"movie", "series", "book", "game"}

func (a *App) initCatalog(ctx context.Context) error {
	p, err := providers.NewFromEnv()
	if err != nil {
		return err
	}
	p.UsePostgres(a.db)
	a.providers = p
	a.fixtureOutage = os.Getenv("SHELF_FIXTURE_OUTAGE")
	if a.fixtureOutage != "" && a.fixtureOutage != "fixture-games" && a.fixtureOutage != "fixture-catalog" {
		return errors.New("SHELF_FIXTURE_OUTAGE must be fixture-games or fixture-catalog")
	}
	return a.purgeDisabled(ctx)
}

func (a *App) allowedProviders() []string {
	enabled := []string{"fixture-catalog", "fixture-games"}
	for _, p := range []string{"tmdb", "openlibrary", "igdb"} {
		if a.providers != nil && a.providers.Enabled(p) {
			enabled = append(enabled, p)
		}
	}
	return enabled
}

// Purge only provider-derived data. The stable app item and user-owned entries
// remain usable even when a commercial agreement or a retention policy changes.
func (a *App) purgeDisabled(ctx context.Context) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	allowed := a.allowedProviders()
	if _, err = tx.Exec(ctx, `UPDATE media_items SET title=NULL,creator=NULL,year=NULL,platform=NULL,source_url=NULL,metadata_provider=NULL
 WHERE metadata_provider IS NOT NULL AND NOT(metadata_provider=ANY($1::text[]))`, allowed); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM external_refs WHERE NOT(provider=ANY($1::text[]))`, allowed); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func fromProvider(t providers.Title) Title {
	return Title{Title: t.Title, Year: t.Year, Kind: t.Kind, Creator: t.Creator, Platform: t.Platform, SourceURL: t.SourceURL, Reference: Reference(t.Reference)}
}

const titleColumns = `m.id::text,m.kind,coalesce(m.title,'Metadata unavailable'),coalesce(m.year,0),coalesce(m.creator,''),coalesce(m.platform,''),coalesce(m.source_url,''),
coalesce(x.provider,''),coalesce(x.namespace,''),coalesce(x.external_id,'')`
const fromItem = ` FROM media_items m LEFT JOIN LATERAL (
 SELECT provider,namespace,external_id FROM external_refs
 WHERE media_id=m.id ORDER BY (provider=m.metadata_provider) DESC NULLS LAST,provider,namespace,external_id LIMIT 1
) x ON true `

func scanTitle(row pgx.Row) (Title, error) {
	var t Title
	err := row.Scan(&t.ID, &t.Kind, &t.Title, &t.Year, &t.Creator, &t.Platform, &t.SourceURL, &t.Reference.Provider, &t.Reference.Namespace, &t.Reference.ExternalID)
	return t, err
}

func (a *App) localSearch(ctx context.Context, q, kind string) ([]Title, error) {
	// Rank each kind independently. A common movie title cannot crowd books or
	// games out of the capped suggestion set.
	rows, err := a.db.Query(ctx, `SELECT id,kind,title,year,creator,platform,source_url,provider,namespace,external_id FROM (
 SELECT m.id::text,m.kind,m.title,coalesce(m.year,0) AS year,coalesce(m.creator,'') AS creator,coalesce(m.platform,'') AS platform,
 coalesce(m.source_url,'') AS source_url,x.provider,x.namespace,x.external_id,
 row_number() OVER (PARTITION BY kind ORDER BY lower(m.title)<>lower($1),lower(m.title),m.id) AS rank`+fromItem+`
 WHERE strpos(lower(m.title),lower($1))>0 AND ($2='' OR m.kind=$2) AND x.provider=ANY($3::text[])
 ) AS found WHERE rank<=5 ORDER BY rank,kind`, q, kind, a.allowedProviders())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var titles []Title
	for rows.Next() {
		t, err := scanTitle(rows)
		if err != nil {
			return nil, err
		}
		titles = append(titles, t)
	}
	return titles, rows.Err()
}

func suggestions(local, fixtures, remote []Title) []Title {
	seen := map[Reference]bool{}
	buckets := map[string][]Title{}
	for _, rows := range [][]Title{local, fixtures, remote} {
		for _, t := range rows {
			if seen[t.Reference] || len(buckets[t.Kind]) >= 5 {
				continue
			}
			seen[t.Reference] = true
			buckets[t.Kind] = append(buckets[t.Kind], t)
		}
	}
	out := []Title{}
	for rank := 0; rank < 5; rank++ {
		for _, k := range catalogKinds {
			if rank < len(buckets[k]) {
				out = append(out, buckets[k][rank])
			}
		}
	}
	return out
}

func (a *App) search(w http.ResponseWriter, r *http.Request, _ store.CurrentSessionRow) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if n := utf8.RuneCountInString(q); n < 2 || n > 120 {
		return problem{422, "invalid_query"}
	}
	kind := r.URL.Query().Get("kind")
	switch kind {
	case "all":
		kind = ""
	case "", "movie", "series", "book", "game":
	default:
		return problem{422, "invalid_kind"}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
	defer cancel()
	type localResult struct {
		titles []Title
		err    error
	}
	dbResults := make(chan localResult, 1)
	go func() { items, err := a.localSearch(ctx, q, kind); dbResults <- localResult{items, err} }()
	fixtures := []Title{}
	outcomes := []providers.Outcome{}
	for _, p := range []string{"fixture-catalog", "fixture-games"} {
		if (kind == "game" && p != "fixture-games") || (kind != "" && kind != "game" && p == "fixture-games") {
			continue
		}
		state := "ok"
		if p == a.fixtureOutage {
			state = "unavailable"
		}
		outcomes = append(outcomes, providers.Outcome{Provider: p, Outcome: state})
	}
	for _, t := range a.catalog {
		if (kind == "" || kind == t.Kind) && t.Reference.Provider != a.fixtureOutage && strings.Contains(strings.ToLower(t.Title), strings.ToLower(q)) {
			fixtures = append(fixtures, t)
		}
	}
	var remote []Title
	if a.providers != nil {
		items, status := a.providers.Search(ctx, q, kind)
		outcomes = append(outcomes, status...)
		for _, t := range items {
			remote = append(remote, fromProvider(t))
		}
	}
	local := <-dbResults
	localState := "ok"
	if local.err != nil {
		localState = "unavailable"
	}
	outcomes = append(outcomes, providers.Outcome{Provider: "local", Outcome: localState})
	for _, source := range outcomes {
		metrics.Info("catalog_lookup", "provider", source.Provider, "outcome", source.Outcome)
	}
	return reply(w, 200, M{"results": suggestions(local.titles, fixtures, remote), "sources": outcomes})
}

type saveInput struct {
	MediaID   string    `json:"mediaId"`
	Kind      string    `json:"kind"`
	Reference Reference `json:"reference"`
}

func (a *App) resolveInput(ctx context.Context, b saveInput) (Title, error) {
	if b.MediaID != "" {
		if !uuid.MatchString(b.MediaID) || b.Reference != (Reference{}) || b.Kind != "" {
			return Title{}, problem{422, "invalid_title"}
		}
		t, err := scanTitle(a.db.QueryRow(ctx, "SELECT "+titleColumns+fromItem+"WHERE m.id=$1", b.MediaID))
		if !errors.Is(err, pgx.ErrNoRows) {
			return t, err
		}
	} else {
		if b.Kind == "" || b.Reference == (Reference{}) {
			return Title{}, problem{422, "invalid_title"}
		}
		t, err := scanTitle(a.db.QueryRow(ctx, "SELECT "+titleColumns+fromItem+`WHERE m.kind=$4 AND m.id=(SELECT media_id FROM external_refs WHERE provider=$1 AND namespace=$2 AND external_id=$3 AND provider=ANY($5::text[]))`, b.Reference.Provider, b.Reference.Namespace, b.Reference.ExternalID, b.Kind, a.allowedProviders()))
		if !errors.Is(err, pgx.ErrNoRows) {
			return t, err
		}
	}
	for _, t := range a.catalog {
		if (b.MediaID != "" && b.MediaID == t.ID) || (b.MediaID == "" && b.Reference == t.Reference && b.Kind == t.Kind) {
			if t.Reference.Provider == a.fixtureOutage {
				return Title{}, problem{503, "provider_unavailable"}
			}
			return t, nil
		}
	}
	if b.MediaID != "" || a.providers == nil {
		return Title{}, problem{422, "invalid_title"}
	}
	remote, err := a.providers.Resolve(ctx, providers.Reference(b.Reference), b.Kind)
	switch {
	case errors.Is(err, providers.ErrInvalid):
		return Title{}, problem{422, "invalid_title"}
	case errors.Is(err, providers.ErrDisabled), errors.Is(err, providers.ErrUnavailable):
		return Title{}, problem{503, "provider_unavailable"}
	case err != nil:
		return Title{}, err
	}
	return fromProvider(remote), nil
}

func materialize(ctx context.Context, tx pgx.Tx, t Title) (string, error) {
	if t.Reference == (Reference{}) && t.ID != "" {
		return t.ID, nil
	}
	ref := t.Reference
	// Recheck after taking a transaction-scoped per-reference lock. Requests
	// racing a remote lookup can never leave orphan rows or duplicate app IDs.
	key := ref.Provider + "/" + ref.Namespace + "/" + ref.ExternalID
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", key); err != nil {
		return "", err
	}
	var id string
	err := tx.QueryRow(ctx, "SELECT media_id::text FROM external_refs WHERE provider=$1 AND namespace=$2 AND external_id=$3", ref.Provider, ref.Namespace, ref.ExternalID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	err = tx.QueryRow(ctx, `INSERT INTO media_items(id,kind,title,year,creator,platform,source_url,metadata_provider)
 VALUES(coalesce(nullif($1,'')::uuid,gen_random_uuid()),$2,$3,nullif($4::integer,0),nullif($5,''),nullif($6,''),nullif($7,''),$8) RETURNING id::text`,
		t.ID, t.Kind, t.Title, t.Year, t.Creator, t.Platform, t.SourceURL, ref.Provider).Scan(&id)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, "INSERT INTO external_refs(provider,namespace,external_id,media_id) VALUES($1,$2,$3,$4)", ref.Provider, ref.Namespace, ref.ExternalID, id)
	return id, err
}

func (a *App) save(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	var b saveInput
	if err := decode(r, &b); err != nil {
		return err
	}
	ctx := r.Context()
	t, err := a.resolveInput(ctx, b)
	if err != nil {
		return err
	}
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	id, err := materialize(ctx, tx, t)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "INSERT INTO library_entries(user_id,media_id) VALUES($1,$2) ON CONFLICT DO NOTHING", s.UserID, id)
	if err != nil {
		return err
	}
	var doc json.RawMessage
	if err = tx.QueryRow(ctx, "SELECT doc FROM entry_documents WHERE user_id=$1 AND media_id=$2", s.UserID, id).Scan(&doc); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	code := 200
	if tag.RowsAffected() == 1 {
		code = 201
	}
	return reply(w, code, doc)
}

func (a *App) titleDetail(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return pgx.ErrNoRows
	}
	var detail Title
	for _, t := range a.catalog {
		if t.ID == id {
			detail = t
			break
		}
	}
	if detail.ID == "" {
		var session []byte
		if c, err := r.Cookie("shelf_session"); err == nil {
			session = hash(c.Value)
		}
		t, err := scanTitle(a.db.QueryRow(r.Context(), "SELECT "+titleColumns+fromItem+` WHERE m.id=$1 AND (
  EXISTS(SELECT 1 FROM sessions WHERE token_hash=$2 AND expires_at>now())
  OR EXISTS(SELECT 1 FROM public_title_ids WHERE media_id=m.id))`, id, session))
		if err != nil {
			return err
		}
		detail = t
	}
	state := "ok"
	if detail.Reference.Provider == "" {
		state = "unavailable"
	}
	reviews, err := a.titleReviews(r.Context(), id)
	if err != nil {
		return err
	}
	return reply(w, 200, struct {
		Title
		ProviderStatus string            `json:"providerStatus"`
		PublicReviews  []json.RawMessage `json:"publicReviews"`
	}{detail, state, reviews})
}
