package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path"
	"regexp"
	"shelf/internal/providers"
	"shelf/internal/store"
	"strings"
	"time"
)

//go:embed migrations/*.sql fixtures/catalog.json
var resources embed.FS

type App struct {
	db            *pgxpool.Pool
	origin        string
	identity      *Identity
	catalog       []Title
	providers     *providers.Registry
	fixtureOutage string
}
type Reference struct {
	Provider   string `json:"provider"`
	Namespace  string `json:"namespace"`
	ExternalID string `json:"externalId"`
}
type Title struct {
	ID        string    `json:"id,omitempty"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Year      int       `json:"year,omitempty"`
	Creator   string    `json:"creator,omitempty"`
	Platform  string    `json:"platform,omitempty"`
	SourceURL string    `json:"sourceUrl,omitempty"`
	Reference Reference `json:"reference"`
}
type problem struct {
	status int
	code   string
}

func (p problem) Error() string { return p.code }

type endpoint func(http.ResponseWriter, *http.Request) error

func token() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func hash(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }
func reply(w http.ResponseWriter, n int, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(n)
	return json.NewEncoder(w).Encode(v)
}
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return problem{422, "invalid_json"}
	}
	if d.Decode(new(any)) != io.EOF {
		return problem{422, "invalid_json"}
	}
	return nil
}
func wrap(f endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := token()[:16]
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := f(w, r); err != nil {
			p := problem{500, "internal_error"}
			if errors.Is(err, pgx.ErrNoRows) {
				p = problem{404, "not_found"}
			} else if !errors.As(err, &p) {
				log.Printf("request %s failed (%T)", id, err)
			}
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(p.status)
			json.NewEncoder(w).Encode(map[string]any{"status": p.status, "code": p.code, "requestId": id})
		}
	}
}
func migrate(ctx context.Context, db *pgxpool.Pool) error {
	tx, e := db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(796313); CREATE TABLE IF NOT EXISTS schema_migrations(name text PRIMARY KEY)"); e != nil {
		return e
	}
	files, e := resources.ReadDir("migrations")
	if e != nil {
		return e
	}
	for _, f := range files {
		var done bool
		if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM schema_migrations WHERE name=$1)", f.Name()).Scan(&done); e != nil {
			return e
		}
		if done {
			continue
		}
		b, e := resources.ReadFile("migrations/" + f.Name())
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, string(b)); e != nil {
			return fmt.Errorf("%s: %w", f.Name(), e)
		}
		if _, e = tx.Exec(ctx, "INSERT INTO schema_migrations VALUES($1)", f.Name()); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

type owned func(http.ResponseWriter, *http.Request, store.CurrentSessionRow) error

func (a *App) private(f owned) endpoint {
	return func(w http.ResponseWriter, r *http.Request) error {
		c, e := r.Cookie("shelf_session")
		if e != nil {
			return problem{401, "sign_in_required"}
		}
		s, e := store.New(a.db).CurrentSession(r.Context(), hash(c.Value))
		if errors.Is(e, pgx.ErrNoRows) {
			return problem{401, "sign_in_required"}
		}
		if e != nil {
			return e
		}
		if r.Method != "GET" && (r.Header.Get("Origin") != a.origin || r.Header.Get("X-CSRF-Token") != s.Csrf) {
			return problem{403, "invalid_csrf"}
		}
		return f(w, r, s)
	}
}

var uuid = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	reg := func(pattern string, f endpoint) { mux.HandleFunc(pattern, wrap(f)) }
	a.reviewRoutes(reg)
	a.listRoutes(reg)
	reg("GET /api/v1/demo", a.demo)
	mux.Handle("GET /covers/", http.FileServer(http.Dir("web/dist")))
	reg("GET /health/live", func(w http.ResponseWriter, r *http.Request) error { return reply(w, 200, "live") })
	reg("GET /health/ready", func(w http.ResponseWriter, r *http.Request) error {
		if e := a.db.Ping(r.Context()); e != nil {
			return problem{503, "database_unavailable"}
		}
		return reply(w, 200, "ready")
	})
	reg("GET /auth/login", a.login)
	reg("GET /auth/callback", a.callback)
	reg("GET /api/v1/me", a.private(func(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
		return reply(w, 200, map[string]string{"handle": s.Handle, "csrf": s.Csrf})
	}))
	reg("POST /auth/logout", a.private(func(w http.ResponseWriter, r *http.Request, s store.CurrentSessionRow) error {
		c, _ := r.Cookie("shelf_session")
		_, e := a.db.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash=$1", hash(c.Value))
		if e != nil {
			return e
		}
		a.cookie(w, "shelf_session", "", -1)
		return reply(w, 200, true)
	}))
	reg("GET /api/v1/search", a.private(a.search))
	reg("GET /api/v1/titles/{id}", a.titleDetail)
	reg("POST /api/v1/library", a.private(a.save))
	reg("GET /api/v1/library", a.private(a.library))
	reg("GET /api/v1/library/{id}", a.private(a.entry))
	reg("PATCH /api/v1/library/{id}", a.private(a.edit))
	mux.Handle("GET /assets/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public,max-age=31536000,immutable")
		http.FileServer(http.Dir("web/dist")).ServeHTTP(w, r)
	}))
	reg("GET /reviews/{id}", func(w http.ResponseWriter, r *http.Request) error {
		id := r.PathValue("id")
		if !uuid.MatchString(id) {
			return pgx.ErrNoRows
		}
		var visible int
		if err := a.db.QueryRow(r.Context(), "SELECT 1 FROM public_reviews WHERE id=$1", id).Scan(&visible); err != nil {
			return err
		}
		http.ServeFile(w, r, "web/dist/index.html")
		return nil
	})
	for _, route := range []string{"/{$}", "/library", "/search", "/settings", "/credits", "/titles/{id}", "/demo", "/lists", "/import"} {
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, "web/dist/index.html")
		})
	}
	return a.observe(mux)
}
func main() {
	slog.SetDefault(metrics)
	ctx := context.Background()
	db, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "migrate":
			if e = migrate(ctx, db); e != nil {
				log.Fatal(e)
			}
			return
		case "maintenance":
			_, e = db.Exec(ctx, "DELETE FROM sessions WHERE expires_at<=now(); DELETE FROM login_attempts WHERE expires_at<=now()")
			if e != nil {
				log.Fatal(e)
			}
			return
		default:
			log.Fatal("unknown command")
		}
	}
	var data struct{ Titles []Title }
	b, _ := resources.ReadFile(path.Join("fixtures", "catalog.json"))
	if e = json.Unmarshal(b, &data); e != nil {
		log.Fatal(e)
	}
	a := App{db: db, origin: strings.TrimRight(os.Getenv("PUBLIC_ORIGIN"), "/"), catalog: data.Titles}
	if a.origin == "" {
		a.origin = "http://localhost:8080"
	}
	if e = a.initCatalog(ctx); e != nil {
		log.Fatal(e)
	}
	if e = a.initIdentity(ctx); e != nil {
		log.Fatal(e)
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	server := http.Server{Addr: addr, Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}
