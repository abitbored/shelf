package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestTypedProgress(t *testing.T) {
	h := setup(t)
	for i, c := range []struct {
		index          int
		valid, invalid string
	}{{0, `{"status":"completed"}`, `{"minutes":10}`}, {2, `{"season":0,"episode":1}`, `{"season":0}`}, {3, `{"percent":100}`, `{"percent":101}`}, {4, `{"minutes":137}`, `{"minutes":-1}`}} {
		id := h.catalog[c.index].ID
		check(t, h.request("POST", "/api/v1/library", fmt.Sprintf("{\"mediaId\":%q}", id), h.one, ""), 201)
		url := "/api/v1/library/" + id
		check(t, h.request("PATCH", url, c.invalid, h.one, `"1"`), 422)
		result := h.request("PATCH", url, c.valid, h.one, `"1"`)
		check(t, result, 200)
		if i > 0 && !strings.Contains(result.Body.String(), "planned") {
			t.Fatal("progress changed status")
		}
	}
}
