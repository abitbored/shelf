package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestCatalogOutageAndLocalPreference(t *testing.T) {
	h := setup(t)
	game := h.catalog[4]
	body := fmt.Sprintf(`{"mediaId":%q}`, game.ID)
	check(t, h.request("POST", "/api/v1/library", body, h.one, ""), 201)
	h.fixtureOutage = "fixture-games"
	result := h.request("GET", "/api/v1/search?q=loom", "", h.one, "")
	check(t, result, 200)
	var found struct {
		Results []Title
		Sources []struct{ Provider, Outcome string }
	}
	if err := json.Unmarshal(result.Body.Bytes(), &found); err != nil {
		t.Fatal(err)
	}
	if len(found.Results) != 5 {
		t.Fatalf("expected five healthy and local records: %s", result.Body)
	}
	seen := map[string]bool{}
	for _, row := range found.Results {
		if seen[row.ID] {
			t.Fatal("duplicate app title", row.ID)
		}
		seen[row.ID] = true
	}
	if !seen[game.ID] || seen[h.catalog[5].ID] {
		t.Fatal("outage visibility", found.Results)
	}
	states := map[string]string{}
	for _, s := range found.Sources {
		states[s.Provider] = s.Outcome
	}
	if states["fixture-games"] != "unavailable" || states["local"] != "ok" || states["fixture-catalog"] != "ok" {
		t.Fatal(states)
	}

	remoteOnly := fmt.Sprintf(`{"mediaId":%q}`, h.catalog[5].ID)
	check(t, h.request("POST", "/api/v1/library", remoteOnly, h.one, ""), 503)
	check(t, h.request("POST", "/api/v1/library", body, h.one, ""), 200)
	check(t, h.request("PATCH", "/api/v1/library/"+game.ID, `{"status":"in_progress"}`, h.one, `"1"`), 200)
	check(t, h.request("GET", "/api/v1/search?q=loom&kind=other", "", h.one, ""), 422)
	check(t, h.request("GET", "/api/v1/titles/"+game.ID, "", "", ""), 200)
}

func TestProviderWithdrawalKeepsStableOwnedReference(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	var id string
	if err := h.db.QueryRow(ctx, `INSERT INTO media_items(kind,title,creator,metadata_provider) VALUES('movie','Synthetic test title','Synthetic test creator','tmdb') RETURNING id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(ctx, `INSERT INTO external_refs VALUES('tmdb','movie','17',$1,now())`, id); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"mediaId":%q}`, id)
	check(t, h.request("POST", "/api/v1/library", body, h.one, ""), 201)
	check(t, h.request("GET", "/api/v1/titles/"+id, "", "", ""), 404)
	if err := h.purgeDisabled(ctx); err != nil {
		t.Fatal(err)
	}
	if err := h.purgeDisabled(ctx); err != nil {
		t.Fatal(err)
	}
	var refs int
	if err := h.db.QueryRow(ctx, "SELECT count(*) FROM external_refs WHERE media_id=$1", id).Scan(&refs); err != nil || refs != 0 {
		t.Fatal("reference retained", refs, err)
	}
	result := h.request("GET", "/api/v1/library/"+id, "", h.one, "")
	check(t, result, 200)
	if strings.Contains(result.Body.String(), "Synthetic test") || !strings.Contains(result.Body.String(), "Metadata unavailable") {
		t.Fatal(result.Body.String())
	}
	check(t, h.request("POST", "/api/v1/library", body, h.one, ""), 200)
	check(t, h.request("PATCH", "/api/v1/library/"+id, `{"status":"completed"}`, h.one, `"1"`), 200)
}
