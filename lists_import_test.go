package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Exercise the authenticated feature routes against real PostgreSQL. The
// subrouter also allows these checks to run before wiring the release milestone.
func collectionHarness(t *testing.T) *harness {
	h := setup(t)
	mux := http.NewServeMux()
	h.listRoutes(func(pattern string, f endpoint) { mux.HandleFunc(pattern, wrap(f)) })
	mux.Handle("/", h.handler)
	h.handler = mux
	return h
}

func TestImportMatchesThenInsertsWithoutOverwriting(t *testing.T) {
	h := collectionHarness(t)
	ctx := context.Background()
	in := M{"version": 1, "entries": []M{
		{"kind": "movie", "title": "Loom at Low Tide", "status": "completed", "rating": 9, "review": M{"body": "  second viewing  ", "spoiler": true, "visibility": "public"}},
		{"kind": "book", "mediaId": h.catalog[3].ID, "percent": 22},
		{"kind": "game", "title": "Uncatalogued game"},
	}}
	encode := func() string {
		b, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	preview := h.request("POST", "/api/v1/import/preview", encode(), h.one, "")
	check(t, preview, 200)
	var out struct{ Rows []matchRow }
	if err := json.Unmarshal(preview.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 3 || out.Rows[0].State != "ambiguous" || len(out.Rows[0].Candidates) != 2 || out.Rows[1].State != "matched" || out.Rows[2].State != "missing" {
		t.Fatal(preview.Body.String())
	}
	check(t, h.request("POST", "/api/v1/import", encode(), h.one, ""), 422)
	in["choices"] = M{"0": h.catalog[2].ID}
	check(t, h.request("POST", "/api/v1/import", encode(), h.one, ""), 422)
	var count int
	if err := h.db.QueryRow(ctx, "SELECT count(*) FROM library_entries").Scan(&count); err != nil || count != 0 {
		t.Fatal("partial write", count, err)
	}
	in["choices"] = M{"0": h.catalog[1].ID}
	first := h.request("POST", "/api/v1/import", encode(), h.one, "")
	check(t, first, 200)
	if !strings.Contains(first.Body.String(), `"added":2`) {
		t.Fatal(first.Body.String())
	}
	var visibility, body string
	var spoiler bool
	if err := h.db.QueryRow(ctx, "SELECT body,visibility,spoiler FROM reviews").Scan(&body, &visibility, &spoiler); err != nil || body != "second viewing" || visibility != "private" || !spoiler {
		t.Fatal(body, visibility, spoiler, err)
	}
	if _, err := h.db.Exec(ctx, "UPDATE library_entries SET rating=2 WHERE media_id=$1", h.catalog[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(ctx, "UPDATE reviews SET body='revised'"); err != nil {
		t.Fatal(err)
	}
	second := h.request("POST", "/api/v1/import", encode(), h.one, "")
	check(t, second, 200)
	if !strings.Contains(second.Body.String(), `"added":0`) {
		t.Fatal(second.Body.String())
	}
	var rating int
	if err := h.db.QueryRow(ctx, "SELECT rating,body FROM library_entries JOIN reviews USING(user_id,media_id)").Scan(&rating, &body); err != nil || rating != 2 || body != "revised" {
		t.Fatal(rating, body, err)
	}
	check(t, h.request("POST", "/api/v1/import/preview", encode(), "", ""), 401)
	exported := h.request("GET", "/api/v1/me/export", "", h.one, "")
	check(t, exported, 200)
	roundTrip := h.request("POST", "/api/v1/import", exported.Body.String(), h.two, "")
	check(t, roundTrip, 200)
	if !strings.Contains(roundTrip.Body.String(), `"added":2`) {
		t.Fatal(roundTrip.Body.String())
	}
	restored := h.request("GET", "/api/v1/library/"+h.catalog[3].ID, "", h.two, "")
	check(t, restored, 200)
	var book struct{ Percent int }
	if err := json.Unmarshal(restored.Body.Bytes(), &book); err != nil || book.Percent != 22 {
		t.Fatal("book progress lost during export/import", restored.Body.String(), err)
	}
}

func TestMixedListsArePrivateAndRevisioned(t *testing.T) {
	h := collectionHarness(t)
	ids := []string{h.catalog[0].ID, h.catalog[2].ID, h.catalog[3].ID, h.catalog[4].ID}
	for _, id := range ids {
		check(t, h.request("POST", "/api/v1/library", fmt.Sprintf(`{"mediaId":%q}`, id), h.one, ""), 201)
	}
	create := h.request("POST", "/api/v1/lists", `{"name":"Weekend"}`, h.one, "")
	check(t, create, 201)
	var created struct{ ID string }
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/lists/" + created.ID
	payload := func(members []string) string {
		b, _ := json.Marshal(M{"name": "Weekend", "mediaIds": members})
		return string(b)
	}
	check(t, h.request("PUT", path, payload(ids), h.two, `"1"`), 404)
	check(t, h.request("PUT", path, payload(ids), h.one, ""), 428)
	edited := h.request("PUT", path, payload(ids), h.one, `"1"`)
	check(t, edited, 200)
	var list struct {
		Revision int
		Items    []struct{ MediaID string }
	}
	if err := json.Unmarshal(edited.Body.Bytes(), &list); err != nil || len(list.Items) != 4 || list.Revision != 2 {
		t.Fatal(edited.Body.String(), err)
	}
	for i, item := range list.Items {
		if item.MediaID != ids[i] {
			t.Fatal("lost list order", list.Items)
		}
	}
	check(t, h.request("PUT", path, payload(ids), h.one, `"1"`), 412)
	check(t, h.request("PUT", path, payload([]string{h.catalog[5].ID}), h.one, `"2"`), 422)
	if list := h.request("GET", "/api/v1/lists", "", h.two, ""); list.Code != 200 || strings.Contains(list.Body.String(), "Weekend") {
		t.Fatal(list.Code, list.Body.String())
	}
	var count int
	if err := h.db.QueryRow(context.Background(), "SELECT count(*) FROM list_members").Scan(&count); err != nil || count != 4 {
		t.Fatal("failed replacement lost members", count, err)
	}
	if _, err := h.db.Exec(context.Background(), "DELETE FROM library_entries WHERE media_id=$1", ids[0]); err != nil {
		t.Fatal(err)
	}
	check(t, h.request("DELETE", path, "", h.one, `"2"`), 412)
	check(t, h.request("DELETE", path, "", h.one, `"3"`), 200)
}
