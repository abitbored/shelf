package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"shelf/internal/store"
)

func (a *App) listRoutes(reg func(string, endpoint)) {
	reg("GET /api/v1/lists", a.private(a.lists))
	reg("POST /api/v1/lists", a.private(a.createList))
	reg("PUT /api/v1/lists/{id}", a.private(a.changeList))
	reg("DELETE /api/v1/lists/{id}", a.private(a.changeList))
	reg("POST /api/v1/import/preview", a.private(a.previewImport))
	reg("POST /api/v1/import", a.private(a.commitImport))
}

const listDocument = `SELECT jsonb_build_object('id',l.id,'name',l.name,'revision',l.revision,'items',
 COALESCE((SELECT jsonb_agg(jsonb_build_object('mediaId',m.id,'title',coalesce(m.title,'Metadata unavailable'),'kind',m.kind)
 ORDER BY lm.position) FROM list_members lm JOIN media_items m ON m.id=lm.media_id WHERE lm.list_id=l.id),'[]'::jsonb))
 FROM media_lists l WHERE l.user_id=$1`

func (a *App) lists(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	rows, err := a.db.Query(r.Context(), listDocument+" ORDER BY lower(l.name),l.id", s.UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	documents := []json.RawMessage{}
	for rows.Next() {
		var d json.RawMessage
		if err = rows.Scan(&d); err != nil {
			return err
		}
		documents = append(documents, d)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return reply(w, 200, M{"lists": documents})
}

func listName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 120 {
		return "", problem{422, "invalid_list_name"}
	}
	return name, nil
}

func (a *App) createList(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	var input struct{ Name string }
	if err := decode(r, &input); err != nil {
		return err
	}
	name, err := listName(input.Name)
	if err != nil {
		return err
	}
	var id string
	if err = a.db.QueryRow(r.Context(), "INSERT INTO media_lists(user_id,name) VALUES($1,$2) RETURNING id::text", s.UserID, name).Scan(&id); err != nil {
		return err
	}
	return reply(w, 201, M{"id": id, "name": name, "revision": 1, "items": []M{}})
}

func (a *App) changeList(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return pgx.ErrNoRows
	}
	rev, err := revision(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var current int64
	if err = tx.QueryRow(ctx, "SELECT revision FROM media_lists WHERE id=$1 AND user_id=$2 FOR UPDATE", id, s.UserID).Scan(&current); err != nil {
		return err
	}
	if rev != current {
		return problem{412, "stale_revision"}
	}
	if r.Method == http.MethodDelete {
		if _, err = tx.Exec(ctx, "DELETE FROM media_lists WHERE id=$1 AND user_id=$2", id, s.UserID); err != nil {
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
		return reply(w, 200, true)
	}
	var input struct {
		Name     string
		MediaIDs []string `json:"mediaIds"`
	}
	if err = decode(r, &input); err != nil {
		return err
	}
	name, err := listName(input.Name)
	if err != nil {
		return err
	}
	if input.MediaIDs == nil {
		return problem{422, "missing_media_ids"}
	}
	seen := map[string]bool{}
	for i, mediaID := range input.MediaIDs {
		mediaID = strings.ToLower(mediaID)
		input.MediaIDs[i] = mediaID
		if !uuid.MatchString(mediaID) || seen[mediaID] {
			return problem{422, "invalid_list_members"}
		}
		seen[mediaID] = true
	}
	if _, err = tx.Exec(ctx, "DELETE FROM list_members WHERE list_id=$1", id); err != nil {
		return err
	}
	// Join against owned entries before inserting. A missing, inaccessible or
	// removed entry rolls the entire list replacement back.
	tag, err := tx.Exec(ctx, `INSERT INTO list_members(list_id,user_id,media_id,position)
 SELECT $1,e.user_id,e.media_id,w.ordinality-1 FROM unnest($3::uuid[]) WITH ORDINALITY w(media_id,ordinality)
 JOIN library_entries e ON e.media_id=w.media_id AND e.user_id=$2`, id, s.UserID, input.MediaIDs)
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(input.MediaIDs) {
		return problem{422, "invalid_list_members"}
	}
	if _, err = tx.Exec(ctx, "UPDATE media_lists SET name=$2,revision=revision+1 WHERE id=$1", id, name); err != nil {
		return err
	}
	var result json.RawMessage
	if err = tx.QueryRow(ctx, listDocument+" AND l.id=$2", s.UserID, id).Scan(&result); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return reply(w, 200, result)
}
