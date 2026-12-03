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
)

type M = map[string]any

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
	var b map[string]json.RawMessage
	if e = decode(r, &b); e != nil {
		return e
	}
	ctx := r.Context()
	tx, e := a.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var current int64
	var kind string
	if e = tx.QueryRow(ctx, "SELECT revision,kind FROM library_entries JOIN media_items ON id=media_id WHERE user_id=$1 AND media_id=$2 FOR UPDATE OF library_entries", s.UserID, id).Scan(&current, &kind); e != nil {
		return e
	}
	if current != rev {
		return problem{412, "stale_revision"}
	}
	if e = validateChanges(kind, b); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE library_entries SET status=coalesce(p->>'status',status),
completed_at=CASE WHEN coalesce(p->>'status',status)='completed' THEN coalesce(completed_at,now()) END,
season=CASE WHEN p?'season' THEN (p->>'season')::int ELSE season END,
episode=CASE WHEN p?'episode' THEN (p->>'episode')::int ELSE episode END,
percent=CASE WHEN p?'percent' THEN (p->>'percent')::int ELSE percent END,
minutes=CASE WHEN p?'minutes' THEN (p->>'minutes')::int ELSE minutes END,
rating=CASE WHEN p?'rating' THEN (p->>'rating')::smallint ELSE rating END,
revision=revision+1,updated_at=now() FROM (SELECT $3::jsonb p) patch WHERE user_id=$1 AND media_id=$2`, s.UserID, id, b)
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
