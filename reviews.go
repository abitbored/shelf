package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"shelf/internal/store"
	"strings"
	"unicode/utf8"
)

func (a *App) reviewRoutes(reg func(string, endpoint)) {
	reg("GET /api/v1/library/{id}/review", a.private(a.ownerReview))
	reg("PUT /api/v1/library/{id}/review", a.private(a.changeReview))
	reg("DELETE /api/v1/library/{id}/review", a.private(a.changeReview))
	reg("DELETE /api/v1/library/{id}", a.private(a.removeEntry))
	reg("GET /api/v1/reviews/{id}", a.publicReview)
	reg("GET /api/v1/reviews/{id}/body", a.reveal)
	reg("POST /api/v1/reviews/{id}/reports", a.private(a.report))
	reg("GET /api/v1/me/export", a.private(a.export))
	reg("PATCH /api/v1/me", a.private(a.handle))
	reg("DELETE /api/v1/me", a.private(a.deleteAccount))
}
func (a *App) ownerReview(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	if !uuid.MatchString(r.PathValue("id")) {
		return pgx.ErrNoRows
	}
	var doc json.RawMessage
	e := a.db.QueryRow(r.Context(), "SELECT doc FROM owner_reviews WHERE user_id=$1 AND media_id=$2", s.UserID, r.PathValue("id")).Scan(&doc)
	if e != nil {
		return e
	}
	return reply(w, 200, doc)
}
func (a *App) changeReview(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return pgx.ErrNoRows
	}
	create := r.Method == "PUT" && r.Header.Get("If-None-Match") == "*"
	var rev int64
	var e error
	if !create {
		rev, e = revision(r)
		if e != nil {
			return e
		}
	}
	ctx := r.Context()
	tx, e := a.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var owned int
	if e = tx.QueryRow(ctx, "SELECT 1 FROM library_entries WHERE user_id=$1 AND media_id=$2 FOR UPDATE", s.UserID, id).Scan(&owned); e != nil {
		return e
	}
	var nowRev int64
	e = tx.QueryRow(ctx, "SELECT revision FROM reviews WHERE user_id=$1 AND media_id=$2 FOR UPDATE", s.UserID, id).Scan(&nowRev)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if create && e == nil {
		return problem{412, "review_exists"}
	}
	if !create {
		if e != nil {
			return e
		}
		if rev != nowRev {
			return problem{412, "stale_revision"}
		}
	}
	if r.Method == "DELETE" {
		if _, e = tx.Exec(ctx, "DELETE FROM reviews WHERE user_id=$1 AND media_id=$2", s.UserID, id); e != nil {
			return e
		}
		if e = tx.Commit(ctx); e != nil {
			return e
		}
		return reply(w, 200, true)
	}
	var b struct {
		Body, Visibility string
		Spoiler          bool
	}
	if e = decode(r, &b); e != nil {
		return e
	}
	b.Body = strings.TrimSpace(b.Body)
	if b.Visibility == "" {
		b.Visibility = "private"
	}
	if b.Body == "" || utf8.RuneCountInString(b.Body) > 5000 || (b.Visibility != "private" && b.Visibility != "public") {
		return problem{422, "invalid_review"}
	}
	if create {
		_, e = tx.Exec(ctx, "INSERT INTO reviews(user_id,media_id,body,visibility,spoiler,published_at) VALUES($1,$2,$3,$4,$5,CASE WHEN $4='public' THEN now() END)", s.UserID, id, b.Body, b.Visibility, b.Spoiler)
	} else {
		_, e = tx.Exec(ctx, "UPDATE reviews SET body=$3,visibility=$4,spoiler=$5,published_at=CASE WHEN $4='public' THEN coalesce(published_at,now()) END,revision=revision+1 WHERE user_id=$1 AND media_id=$2", s.UserID, id, b.Body, b.Visibility, b.Spoiler)
	}
	if e != nil {
		return e
	}
	var d json.RawMessage
	if e = tx.QueryRow(ctx, "SELECT doc FROM owner_reviews WHERE user_id=$1 AND media_id=$2", s.UserID, id).Scan(&d); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return reply(w, 200, d)
}
func (a *App) publicReview(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return pgx.ErrNoRows
	}
	var d json.RawMessage
	if e := a.db.QueryRow(r.Context(), "SELECT doc FROM public_reviews WHERE id=$1", id).Scan(&d); e != nil {
		return e
	}
	return reply(w, 200, d)
}
func (a *App) reveal(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return pgx.ErrNoRows
	}
	var b string
	if e := a.db.QueryRow(r.Context(), "SELECT body FROM public_reviews WHERE id=$1", id).Scan(&b); e != nil {
		return e
	}
	return reply(w, 200, M{"body": b})
}
func (a *App) report(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return pgx.ErrNoRows
	}
	var b struct{ Reason string }
	if e := decode(r, &b); e != nil {
		return e
	}
	b.Reason = strings.TrimSpace(b.Reason)
	if b.Reason == "" || utf8.RuneCountInString(b.Reason) > 500 {
		return problem{422, "invalid_reason"}
	}
	var exists bool
	e := a.db.QueryRow(r.Context(), `WITH visible AS (SELECT id FROM public_reviews WHERE id=$1), added AS (INSERT INTO review_reports(review_id,reporter_id,reason) SELECT id,$2,$3 FROM visible ON CONFLICT DO NOTHING) SELECT EXISTS(SELECT FROM visible)`, id, s.UserID, b.Reason).Scan(&exists)
	if e != nil {
		return e
	}
	if !exists {
		return pgx.ErrNoRows
	}
	return reply(w, 200, true)
}
func (a *App) removeEntry(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return pgx.ErrNoRows
	}
	rev, e := revision(r)
	if e != nil {
		return e
	}
	tag, e := a.db.Exec(r.Context(), "DELETE FROM library_entries WHERE user_id=$1 AND media_id=$2 AND revision=$3", s.UserID, id, rev)
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		var n int
		if e = a.db.QueryRow(r.Context(), "SELECT 1 FROM library_entries WHERE user_id=$1 AND media_id=$2", s.UserID, id).Scan(&n); e != nil {
			return e
		}
		return problem{412, "stale_revision"}
	}
	return reply(w, 200, true)
}
func (a *App) titleReviews(ctx context.Context, id string) ([]json.RawMessage, error) {
	rows, e := a.db.Query(ctx, "SELECT doc FROM public_reviews WHERE media_id=$1 ORDER BY published_at DESC,id LIMIT 50", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var d json.RawMessage
		if e = rows.Scan(&d); e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
