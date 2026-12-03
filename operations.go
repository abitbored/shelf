package main

import (
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

var metrics = slog.New(slog.NewJSONHandler(os.Stdout, nil))

type accessWindow struct {
	until time.Time
	count int
}
type limits struct {
	sync.Mutex
	byClient  map[string]accessWindow
	nextSweep time.Time
}

func (l *limits) allow(key string, max int, now time.Time) bool {
	l.Lock()
	defer l.Unlock()
	if !now.Before(l.nextSweep) {
		for k, v := range l.byClient {
			if !now.Before(v.until) {
				delete(l.byClient, k)
			}
		}
		l.nextSweep = now.Add(time.Minute)
	}
	v := l.byClient[key]
	if !now.Before(v.until) {
		if len(l.byClient) >= 16384 && v.until.IsZero() {
			return false
		}
		v = accessWindow{until: now.Add(time.Minute)}
	}
	if v.count >= max {
		return false
	}
	v.count++
	l.byClient[key] = v
	return true
}

type accessWriter struct {
	http.ResponseWriter
	status int
}

func (w *accessWriter) WriteHeader(n int) {
	if w.status == 0 {
		w.status = n
		w.ResponseWriter.WriteHeader(n)
	}
}
func (w *accessWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(p)
}
func (w *accessWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (a *App) observe(next http.Handler) http.Handler {
	limiter := limits{byClient: map[string]accessWindow{}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		record := &accessWriter{ResponseWriter: w}
		group := ""
		limit := 0
		switch {
		case r.URL.Path == "/auth/login":
			group = "login"
			limit = 60
		case r.URL.Path == "/api/v1/search":
			group = "search"
			limit = 600
		case r.Method != "GET" && r.Method != "HEAD":
			group = "write"
			limit = 240
		}
		if group != "" {
			host, _, _ := net.SplitHostPort(r.RemoteAddr)
			if !limiter.allow(group+"|"+host, limit, started) {
				w.Header().Set("Retry-After", "60")
				wrap(func(w http.ResponseWriter, r *http.Request) error { return problem{429, "rate_limited"} })(record, r)
				return
			}
		}
		next.ServeHTTP(record, r)
		if r.Pattern == "" {
			return
		}
		stat := a.db.Stat()
		metrics.Info("http_request", "route", r.Pattern, "status", record.status, "duration_ms", time.Since(started).Milliseconds(), "request_id", record.Header().Get("X-Request-ID"), "db_acquired", stat.AcquiredConns(), "db_max", stat.MaxConns())
	})
}

func (a *App) demo(w http.ResponseWriter, r *http.Request) error {
	entries := []M{}
	for _, t := range a.catalog {
		e := M{"mediaId": t.ID, "kind": t.Kind, "title": t.Title, "year": t.Year, "creator": t.Creator, "revision": 1, "status": "planned", "completedAt": nil, "rating": nil}
		switch t.Kind {
		case "series":
			e["season"], e["episode"], e["status"] = 0, 2, "in_progress"
		case "book":
			e["percent"], e["status"] = 38, "in_progress"
		case "game":
			e["minutes"], e["status"] = 95, "paused"
		}
		entries = append(entries, e)
	}
	return reply(w, 200, M{"entries": entries})
}
