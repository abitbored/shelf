package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"shelf/internal/store"
)

type importedReview struct {
	Body    string
	Spoiler bool
}
type importedEntry struct {
	MediaID                                   string `json:"mediaId"`
	Title, Kind, Status                       string
	CompletedAt                               *time.Time
	Season, Episode, Percent, Minutes, Rating *int
	Review                                    *importedReview
}
type importFile struct {
	Version int
	Entries []json.RawMessage
	Choices map[string]string
}
type importCandidate struct {
	MediaID string `json:"mediaId"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Creator string `json:"creator,omitempty"`
	Year    int    `json:"year,omitempty"`
}
type matchRow struct {
	Index      int               `json:"index"`
	State      string            `json:"state"`
	Candidates []importCandidate `json:"candidates"`
}
type importRow struct {
	entry importedEntry
	id    string
}
type matchSet struct {
	rows    []matchRow
	entries []importedEntry
	catalog map[string]Title
	choices map[string]string
}

func readImport(r *http.Request) ([]importedEntry, map[string]string, error) {
	var file importFile
	if err := decode(r, &file); err != nil {
		return nil, nil, err
	}
	if file.Version != 1 || file.Entries == nil || len(file.Entries) > 500 {
		return nil, nil, problem{422, "invalid_import_file"}
	}
	for key := range file.Choices {
		idx, err := strconv.Atoi(key)
		if err != nil || idx < 0 || idx >= len(file.Entries) || strconv.Itoa(idx) != key {
			return nil, nil, problem{422, "invalid_import_choice"}
		}
	}
	entries := make([]importedEntry, 0, len(file.Entries))
	for _, raw := range file.Entries {
		// Export includes generated identifiers and moderation details. Only
		// user-editable fields from a row can reach an import write.
		var e importedEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, nil, problem{422, "invalid_import_row"}
		}
		if e.MediaID != "" && !uuid.MatchString(e.MediaID) {
			return nil, nil, problem{422, "invalid_title"}
		}
		e.MediaID = strings.ToLower(e.MediaID)
		e.Title = strings.TrimSpace(e.Title)
		if e.MediaID == "" && e.Title == "" {
			return nil, nil, problem{422, "invalid_title"}
		}
		switch e.Kind {
		case "movie", "series", "book", "game":
		default:
			return nil, nil, problem{422, "invalid_kind"}
		}
		if e.Status == "" {
			e.Status = "planned"
		}
		fields := map[string]json.RawMessage{}
		status, _ := json.Marshal(e.Status)
		fields["status"] = status
		for field, v := range map[string]*int{"season": e.Season, "episode": e.Episode, "percent": e.Percent, "minutes": e.Minutes} {
			if v != nil {
				fields[field] = json.RawMessage(strconv.Itoa(*v))
			}
		}
		if err := validateChanges(e.Kind, fields); err != nil {
			return nil, nil, err
		}
		if e.Rating != nil && (*e.Rating < 1 || *e.Rating > 10) {
			return nil, nil, problem{422, "invalid_rating"}
		}
		if e.Review != nil {
			e.Review.Body = strings.TrimSpace(e.Review.Body)
			if n := utf8.RuneCountInString(e.Review.Body); n < 1 || n > 5000 {
				return nil, nil, problem{422, "invalid_review"}
			}
		}
		entries = append(entries, e)
	}
	return entries, file.Choices, nil
}

func (a *App) matches(ctx context.Context, tx pgx.Tx, r *http.Request, userID string) (matchSet, error) {
	entries, choices, err := readImport(r)
	if err != nil {
		return matchSet{}, err
	}
	ids := []string{}
	names := []string{}
	for _, e := range entries {
		if e.MediaID != "" {
			ids = append(ids, e.MediaID)
		}
		if e.Title != "" {
			names = append(names, strings.ToLower(e.Title))
		}
	}
	catalog := map[string]Title{}
	for _, t := range a.catalog {
		if t.Reference.Provider != a.fixtureOutage {
			catalog[t.ID] = t
		}
	}
	// One lookup covers the entire preview, including retained records whose
	// display metadata has been withdrawn. Never send imported titles upstream.
	rows, err := tx.Query(ctx, "SELECT "+titleColumns+fromItem+" WHERE m.id=ANY($1::uuid[]) OR lower(m.title)=ANY($2::text[])", ids, names)
	if err != nil {
		return matchSet{}, err
	}
	for rows.Next() {
		t, err := scanTitle(rows)
		if err != nil {
			rows.Close()
			return matchSet{}, err
		}
		catalog[t.ID] = t
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return matchSet{}, err
	}
	ids = ids[:0]
	for id := range catalog {
		ids = append(ids, id)
	}
	owned := map[string]bool{}
	rows, err = tx.Query(ctx, "SELECT media_id::text FROM library_entries WHERE user_id=$1 AND media_id=ANY($2::uuid[])", userID, ids)
	if err != nil {
		return matchSet{}, err
	}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return matchSet{}, err
		}
		owned[id] = true
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return matchSet{}, err
	}
	byName := map[[2]string][]Title{}
	for _, t := range catalog {
		key := [2]string{t.Kind, strings.ToLower(t.Title)}
		byName[key] = append(byName[key], t)
	}
	result := matchSet{entries: entries, catalog: catalog, choices: choices, rows: make([]matchRow, 0, len(entries))}
	for index, e := range entries {
		candidates := byName[[2]string{e.Kind, strings.ToLower(e.Title)}]
		if e.MediaID != "" {
			if exact, ok := catalog[e.MediaID]; ok {
				if exact.Kind != e.Kind {
					return matchSet{}, problem{422, "invalid_kind"}
				}
				candidates = []Title{exact}
			}
		}
		row := matchRow{Index: index, State: "missing", Candidates: []importCandidate{}}
		for _, t := range candidates {
			row.Candidates = append(row.Candidates, importCandidate{t.ID, t.Title, t.Kind, t.Creator, t.Year})
		}
		sort.Slice(row.Candidates, func(i, j int) bool { return row.Candidates[i].MediaID < row.Candidates[j].MediaID })
		switch len(row.Candidates) {
		case 0:
		case 1:
			row.State = "matched"
			if owned[row.Candidates[0].MediaID] {
				row.State = "existing"
			}
		default:
			row.State = "ambiguous"
		}
		result.rows = append(result.rows, row)
	}
	return result, nil
}

func (a *App) previewImport(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	set, err := a.matches(ctx, tx, r, s.UserID)
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return reply(w, 200, M{"rows": set.rows})
}

func (set matchSet) selected() ([]importRow, error) {
	selected := []importRow{}
	for i, row := range set.rows {
		choice := set.choices[strconv.Itoa(i)]
		if choice == "skip" {
			continue
		}
		if choice == "" {
			switch row.State {
			case "missing", "existing":
				continue
			case "ambiguous":
				return nil, problem{422, "ambiguous_import_row"}
			default:
				choice = row.Candidates[0].MediaID
			}
		}
		valid := false
		for _, c := range row.Candidates {
			if c.MediaID == choice {
				valid = true
				break
			}
		}
		if !valid {
			return nil, problem{422, "invalid_import_choice"}
		}
		selected = append(selected, importRow{set.entries[i], choice})
	}
	// Give concurrent imports a consistent lock order. Stable sorting preserves
	// first-row-wins semantics for duplicates inside one file.
	sort.SliceStable(selected, func(i, j int) bool { return selected[i].id < selected[j].id })
	return selected, nil
}

func (a *App) commitImport(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	set, err := a.matches(ctx, tx, r, s.UserID)
	if err != nil {
		return err
	}
	selected, err := set.selected()
	if err != nil {
		return err
	}
	added := 0
	for _, row := range selected {
		id, err := materialize(ctx, tx, set.catalog[row.id])
		if err != nil {
			return err
		}
		e := row.entry
		tag, err := tx.Exec(ctx, `INSERT INTO library_entries(user_id,media_id,status,completed_at,season,episode,percent,minutes,rating)
   VALUES($1,$2,$3,CASE WHEN $3='completed' THEN coalesce($4::timestamptz,now()) END,$5,$6,$7,$8,$9)
   ON CONFLICT(user_id,media_id) DO NOTHING`, s.UserID, id, e.Status, e.CompletedAt, e.Season, e.Episode, e.Percent, e.Minutes, e.Rating)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		added++
		if e.Review != nil {
			if _, err = tx.Exec(ctx, `INSERT INTO reviews(user_id,media_id,body,spoiler,visibility) VALUES($1,$2,$3,$4,'private')`, s.UserID, id, e.Review.Body, e.Review.Spoiler); err != nil {
				return err
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return reply(w, 200, M{"added": added, "skipped": len(set.rows) - added})
}
