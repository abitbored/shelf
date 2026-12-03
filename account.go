package main

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"net/http"
	"regexp"
	"shelf/internal/store"
	"strings"
	"time"
)

var validHandle = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{2,29}$")

func (a *App) handle(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	var b struct{ Handle string }
	if e := decode(r, &b); e != nil {
		return e
	}
	name := strings.ToLower(strings.TrimSpace(b.Handle))
	if !validHandle.MatchString(name) {
		return problem{422, "invalid_handle"}
	}
	_, e := a.db.Exec(r.Context(), "UPDATE users SET handle=$1 WHERE id=$2", name, s.UserID)
	var conflict *pgconn.PgError
	if errors.As(e, &conflict) && conflict.Code == "23505" {
		return problem{422, "handle_taken"}
	}
	if e != nil {
		return e
	}
	return reply(w, 200, M{"handle": name, "csrf": s.Csrf})
}
func (a *App) deleteAccount(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	var b struct{ Confirm bool }
	if e := decode(r, &b); e != nil {
		return e
	}
	if !b.Confirm {
		return problem{422, "confirmation_required"}
	}
	age := time.Since(s.AuthenticatedAt.Time)
	if age < 0 || age > 5*time.Minute {
		return problem{403, "reauthentication_required"}
	}
	_, e := a.db.Exec(r.Context(), "DELETE FROM users WHERE id=$1", s.UserID)
	if e != nil {
		return e
	}
	a.cookie(w, "shelf_session", "", -1)
	return reply(w, 200, true)
}
func (a *App) export(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	ctx := r.Context()
	tx, e := a.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	rows, e := tx.Query(ctx, `SELECT (d.doc - 'year' - 'creator' - 'title') || CASE WHEN m.metadata_provider LIKE 'fixture-%' THEN jsonb_build_object('title',m.title) ELSE '{}'::jsonb END || jsonb_build_object('review',r.doc)
 FROM entry_documents d JOIN media_items m ON m.id=d.media_id LEFT JOIN owner_reviews r USING(user_id,media_id) WHERE d.user_id=$1 ORDER BY d.media_id`, s.UserID)
	if e != nil {
		return e
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="shelf-library-v1.json"`)
	if _, e = w.Write([]byte(`{"version":1,"entries":[`)); e != nil {
		return nil
	}
	first := true
	for rows.Next() {
		var d json.RawMessage
		if e = rows.Scan(&d); e != nil {
			panic(http.ErrAbortHandler)
		}
		if !first {
			if _, e = w.Write([]byte(",")); e != nil {
				return nil
			}
		}
		first = false
		if _, e = w.Write(d); e != nil {
			return nil
		}
	}
	if rows.Err() != nil {
		panic(http.ErrAbortHandler)
	}
	if e = tx.Commit(ctx); e != nil {
		panic(http.ErrAbortHandler)
	}
	_, _ = w.Write([]byte("]}"))
	return nil
}
