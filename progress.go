package main

import (
	"encoding/json"
	"fmt"
)

func validateChanges(kind string, fields map[string]json.RawMessage) error {
	if len(fields) == 0 {
		return problem{422, "empty_patch"}
	}
	_, season := fields["season"]
	_, episode := fields["episode"]
	if season != episode || (season && (string(fields["season"]) == "null") != (string(fields["episode"]) == "null")) {
		return problem{422, "invalid_bookmark"}
	}
	for field, raw := range fields {
		if field == "status" {
			var s string
			if json.Unmarshal(raw, &s) == nil {
				switch s {
				case "planned", "in_progress", "completed", "paused", "dropped":
					continue
				}
			}
			return problem{422, "invalid_status"}
		}
		var min, max int64 = 0, 2147483647
		switch field {
		case "rating":
			min, max = 1, 10
		case "season", "episode":
			if kind != "series" {
				return problem{422, "invalid_progress_kind"}
			}
			if field == "episode" {
				min = 1
			}
		case "percent":
			if kind != "book" {
				return problem{422, "invalid_progress_kind"}
			}
			max = 100
		case "minutes":
			if kind != "game" {
				return problem{422, "invalid_progress_kind"}
			}
		default:
			return problem{422, "unknown_field"}
		}
		if string(raw) == "null" {
			continue
		}
		var n int64
		if e := json.Unmarshal(raw, &n); e != nil || n < min || n > max {
			return problem{422, fmt.Sprintf("invalid_%s", field)}
		}
	}
	return nil
}
