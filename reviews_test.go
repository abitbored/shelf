package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestReviewLifecycle(t *testing.T) {
	h := setup(t)
	id := h.catalog[0].ID
	entry := "/api/v1/library/" + id
	review := entry + "/review"
	check(t, h.request("POST", "/api/v1/library", fmt.Sprintf("{\"mediaId\":%q}", id), h.one, ""), 201)
	for _, bad := range []string{"0", "11", "3.5"} {
		check(t, h.request("PATCH", entry, `{"rating":`+bad+"}", h.one, `"1"`), 422)
	}
	for i, n := range []string{"1", "10", "null"} {
		check(t, h.request("PATCH", entry, `{"rating":`+n+"}", h.one, fmt.Sprintf("\"%d\"", i+1)), 200)
	}
	content := `{"body":"Ending revealed 🐚","visibility":"private","spoiler":true}`
	r := h.request("PUT", review, content, h.one, "*")
	check(t, r, 200)
	var d struct{ ID string }
	if e := json.Unmarshal(r.Body.Bytes(), &d); e != nil {
		t.Fatal(e)
	}
	url := "/api/v1/reviews/" + d.ID
	check(t, h.request("GET", url, "", "", ""), 404)
	check(t, h.request("GET", url+"/body", "", "", ""), 404)
	check(t, h.request("PUT", review, content, h.two, `"1"`), 404)
	pub := strings.Replace(content, "private", "public", 1)
	check(t, h.request("PUT", review, pub, h.one, `"1"`), 200)
	p := h.request("GET", url, "", "", "")
	check(t, p, 200)
	if strings.Contains(p.Body.String(), "Ending") || strings.Contains(p.Body.String(), "\"body\"") || p.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("spoiler leaked")
	}
	detail := h.request("GET", "/api/v1/titles/"+id, "", "", "")
	check(t, detail, 200)
	if strings.Contains(detail.Body.String(), "Ending") {
		t.Fatal("title spoiler leak")
	}
	body := h.request("GET", url+"/body", "", "", "")
	check(t, body, 200)
	if !strings.Contains(body.Body.String(), "Ending") {
		t.Fatal("missing reveal")
	}
	check(t, h.request("POST", url+"/reports", `{"reason":"check"}`, "", ""), 401)
	check(t, h.request("POST", url+"/reports", `{"reason":"check"}`, h.two, ""), 200)
	check(t, h.request("PUT", review, content, h.one, `"2"`), 200)
	check(t, h.request("GET", url, "", "", ""), 404)
	check(t, h.request("GET", url+"/body", "", "", ""), 404)
	check(t, h.request("PUT", review, pub, h.one, `"3"`), 200)
	if _, e := h.db.Exec(context.Background(), "UPDATE reviews SET moderation='hidden',revision=revision+1 WHERE id=$1", d.ID); e != nil {
		t.Fatal(e)
	}
	check(t, h.request("PUT", review, pub, h.one, `"5"`), 200)
	check(t, h.request("GET", url, "", "", ""), 404)
	check(t, h.request("GET", url+"/body", "", "", ""), 404)
	own := h.request("GET", review, "", h.one, "")
	check(t, own, 200)
	if !strings.Contains(own.Body.String(), "hidden") {
		t.Fatal("moderation cleared")
	}
	export := h.request("GET", "/api/v1/me/export", "", h.one, "")
	check(t, export, 200)
	var file struct {
		Version int
		Entries []struct {
			MediaID string
			Review  struct{ Body string }
		}
	}
	if e := json.Unmarshal(export.Body.Bytes(), &file); e != nil || file.Version != 1 || len(file.Entries) != 1 || file.Entries[0].MediaID != id || file.Entries[0].Review.Body != "Ending revealed 🐚" {
		t.Fatalf("export: %s %v", export.Body.String(), e)
	}
	check(t, h.request("DELETE", "/api/v1/me", `{"confirm":true}`, h.one, ""), 200)
	check(t, h.request("GET", "/api/v1/me", "", h.one, ""), 401)
	check(t, h.request("GET", url, "", "", ""), 404)
	var count int
	for _, tbl := range []string{"library_entries", "reviews", "review_reports"} {
		if e := h.db.QueryRow(context.Background(), "SELECT count(*) FROM "+tbl).Scan(&count); e != nil || count != 0 {
			t.Fatalf("%s: %d %v", tbl, count, e)
		}
	}
}
