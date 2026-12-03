package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

type harness struct {
	*App
	handler  http.Handler
	one, two string
}

func setup(t *testing.T) *harness {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL integration tests")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	name := "shelftest_" + fmt.Sprintf("%x", hash(token())[:6])
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+name); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = name
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		db.Close()
		_, err := admin.Exec(ctx, "DROP SCHEMA "+name+" CASCADE")
		admin.Close()
		if err != nil {
			t.Error(err)
		}
	})
	if e = migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	if e = migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	var catalog struct{ Titles []Title }
	b, _ := resources.ReadFile("fixtures/catalog.json")
	if e = json.Unmarshal(b, &catalog); e != nil {
		t.Fatal(e)
	}
	a := &App{db: db, origin: "http://localhost:8080", catalog: catalog.Titles}
	h := &harness{App: a, handler: a.routes(), one: token(), two: token()}
	for _, key := range []string{h.one, h.two} {
		_, e = db.Exec(ctx, "WITH u AS (INSERT INTO users(handle) VALUES($1) RETURNING id) INSERT INTO sessions SELECT $2,id,'csrf',now(),now()+interval '1 hour' FROM u", key, hash(key))
		if e != nil {
			t.Fatal(e)
		}
	}
	return h
}
func (h *harness) request(method, path, body, key, match string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		r.AddCookie(&http.Cookie{Name: "shelf_session", Value: key})
		r.Header.Set("X-CSRF-Token", "csrf")
		r.Header.Set("Origin", h.origin)
	}
	if match == "*" {
		r.Header.Set("If-None-Match", match)
	} else if match != "" {
		r.Header.Set("If-Match", match)
	}
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, r)
	return w
}
func check(t *testing.T, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("wanted %d got %d: %s", code, w.Code, w.Body.String())
	}
}
func TestMovieSlice(t *testing.T) {
	h := setup(t)
	entry := "/api/v1/library/" + h.catalog[0].ID
	body := fmt.Sprintf("{\"mediaId\":%q}", h.catalog[0].ID)
	check(t, h.request("GET", "/api/v1/library", "", "", ""), 401)
	r := h.request("GET", "/api/v1/search?q=loom&kind=movie", "", h.one, "")
	check(t, r, 200)
	if !strings.Contains(r.Body.String(), "2014") || !strings.Contains(r.Body.String(), "2023") {
		t.Fatal(r.Body.String())
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); codes <- h.request("POST", "/api/v1/library", body, h.one, "").Code }()
	}
	wg.Wait()
	close(codes)
	sum := 0
	for c := range codes {
		sum += c
	}
	if sum != 401 {
		t.Fatalf("concurrent save status sum %d", sum)
	}
	for _, tbl := range []string{"media_items", "external_refs", "library_entries"} {
		var n int
		if e := h.db.QueryRow(context.Background(), "SELECT count(*) FROM "+tbl).Scan(&n); e != nil || n != 1 {
			t.Fatalf("%s count %d, %v", tbl, n, e)
		}
	}
	check(t, h.request("GET", entry, "", h.two, ""), 404)
	check(t, h.request("PATCH", entry, `{"status":"planned"}`, h.two, `"1"`), 404)
	check(t, h.request("PATCH", entry, `{"status":"completed"}`, h.one, ""), 428)
	check(t, h.request("PATCH", entry, `{"status":"completed"}`, h.one, `"1"`), 200)
	check(t, h.request("PATCH", entry, `{"status":"paused"}`, h.one, `"1"`), 412)
	repeat := h.request("POST", "/api/v1/library", body, h.one, "")
	check(t, repeat, 200)
	if !strings.Contains(repeat.Body.String(), "completed") {
		t.Fatal("duplicate overwrote status")
	}
	check(t, h.request("GET", "/api/v1/library", "", h.one, ""), 200)
}
