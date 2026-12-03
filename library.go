package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"shelf/internal/store"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type M = map[string]any

func (a *App) search(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if n := utf8.RuneCountInString(q); n < 2 || n > 120 {
		return problem{422, "invalid_query"}
	}
	results := []Title{}
	for _, t := range a.catalog {
		if t.Kind == "movie" && strings.Contains(strings.ToLower(t.Title), q) {
			results = append(results, t)
			if len(results) == 5 {
				break
			}
		}
	}
	return reply(w, 200, M{"results": results, "sources": []M{{"provider": "fixture-catalog", "outcome": "ok"}}})
}

type saveInput struct {
	MediaID   string    `json:"mediaId"`
	Kind      string    `json:"kind"`
	Reference Reference `json:"reference"`
}

func (a *App) save(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	var b saveInput
	if e := decode(r, &b); e != nil {
		return e
	}
	var t Title
	for _, v := range a.catalog {
		if v.Kind == "movie" && ((v.ID == b.MediaID && b.Reference.Provider == "") || (b.MediaID == "" && v.Reference == b.Reference && v.Kind == b.Kind)) {
			t = v
			break
		}
	}
	if t.ID == "" {
		return problem{422, "invalid_title"}
	}
	ctx := r.Context()
	tx, e := a.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "INSERT INTO media_items(id,kind,title,year,creator) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", t.ID, t.Kind, t.Title, t.Year, t.Creator); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "INSERT INTO external_refs(provider,namespace,external_id,media_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING", t.Reference.Provider, t.Reference.Namespace, t.Reference.ExternalID, t.ID); e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, "INSERT INTO library_entries(user_id,media_id) VALUES($1,$2) ON CONFLICT DO NOTHING", s.UserID, t.ID)
	if e != nil {
		return e
	}
	var doc json.RawMessage
	if e = tx.QueryRow(ctx, "SELECT doc FROM entry_documents WHERE user_id=$1 AND media_id=$2", s.UserID, t.ID).Scan(&doc); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	code := 200
	if tag.RowsAffected() == 1 {
		code = 201
	}
	return reply(w, code, doc)
}
func (a *App) entry(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	var doc json.RawMessage
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return pgx.ErrNoRows
	}
	e := a.db.QueryRow(r.Context(), "SELECT doc FROM entry_documents WHERE user_id=$1 AND media_id=$2", s.UserID, id).Scan(&doc)
	if e != nil {
		return e
	}
	return reply(w, 200, doc)
}

type pageCursor struct {
	Time                      time.Time
	ID                        string
	Title, Sort, Kind, Status string
}

func (a *App) library(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	q := r.URL.Query()
	limit := 50
	if q.Has("limit") {
		n, e := strconv.Atoi(q.Get("limit"))
		if e != nil || n < 1 || n > 50 {
			return problem{422, "invalid_limit"}
		}
		limit = n
	}
	cur := pageCursor{}
	sort := q.Get("sort")
	kind, status := q.Get("kind"), q.Get("status")
	if sort != "" && sort != "title" && sort != "recent" {
		return problem{422, "invalid_sort"}
	}
	if q.Has("cursor") {
		raw, e := base64.RawURLEncoding.DecodeString(q.Get("cursor"))
		if e != nil || json.Unmarshal(raw, &cur) != nil || !uuid.MatchString(cur.ID) || cur.Sort != sort || cur.Kind != kind || cur.Status != status {
			return problem{422, "invalid_cursor"}
		}
	}
	order := "updated_at DESC,media_id DESC"
	after := "(updated_at,media_id)<($4,$5::uuid)"
	var key any = cur.Time
	if sort == "title" {
		order = "coalesce(title,''),media_id"
		after = "(coalesce(title,''),media_id)>($4,$5::uuid)"
		key = cur.Title
	}
	var lastID any
	if cur.ID != "" {
		lastID = cur.ID
	}
	rows, e := a.db.Query(r.Context(), "SELECT doc,updated_at,media_id,coalesce(title,'') FROM entry_documents WHERE user_id=$1 AND ($2='' OR kind=$2) AND ($3='' OR status=$3) AND ($5::uuid IS NULL OR "+after+") ORDER BY "+order+" LIMIT $6", s.UserID, kind, status, key, lastID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	docs := []json.RawMessage{}
	var next any
	for rows.Next() {
		if len(docs) == limit {
			b, _ := json.Marshal(cur)
			next = base64.RawURLEncoding.EncodeToString(b)
			break
		}
		var d json.RawMessage
		if e = rows.Scan(&d, &cur.Time, &cur.ID, &cur.Title); e != nil {
			return e
		}
		cur.Sort, cur.Kind, cur.Status = sort, kind, status
		docs = append(docs, d)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	return reply(w, 200, M{"entries": docs, "nextCursor": next})
}
func revision(r *http.Request) (int64, error) {
	h := r.Header.Get("If-Match")
	if h == "" {
		return 0, problem{428, "revision_required"}
	}
	n, e := strconv.ParseInt(strings.Trim(h, "\""), 10, 64)
	if e != nil || h != fmt.Sprintf("\"%d\"", n) || n < 1 {
		return 0, problem{412, "stale_revision"}
	}
	return n, nil
}
func (a *App) edit(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	rev, e := revision(r)
	if e != nil {
		return e
	}
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return pgx.ErrNoRows
	}
	var b struct{ Status string }
	if e = decode(r, &b); e != nil {
		return e
	}
	switch b.Status {
	case "planned", "completed", "in_progress", "dropped", "paused":
	default:
		return problem{422, "invalid_status"}
	}
	ctx := r.Context()
	tx, e := a.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var current int64
	if e = tx.QueryRow(ctx, "SELECT revision FROM library_entries WHERE user_id=$1 AND media_id=$2 FOR UPDATE", s.UserID, id).Scan(&current); e != nil {
		return e
	}
	if current != rev {
		return problem{412, "stale_revision"}
	}
	_, e = tx.Exec(ctx, "UPDATE library_entries SET status=$3,completed_at=CASE WHEN $3='completed' THEN coalesce(completed_at,now()) END,revision=revision+1,updated_at=now() WHERE user_id=$1 AND media_id=$2", s.UserID, id, b.Status)
	if e != nil {
		return e
	}
	var d json.RawMessage
	if e = tx.QueryRow(ctx, "SELECT doc FROM entry_documents WHERE user_id=$1 AND media_id=$2", s.UserID, id).Scan(&d); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 200, d)
}

var _ = errors.Is
