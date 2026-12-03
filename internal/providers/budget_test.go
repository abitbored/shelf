package providers

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresBudgetSharedAcrossInstances(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL budget checks")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("shelf_provider_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(ctx, "CREATE TABLE provider_budgets(provider text PRIMARY KEY,next_at timestamptz NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	first, second := registry(t), registry(t)
	first.UsePostgres(db)
	second.UsePostgres(db)
	if err = first.reserve(ctx, "igdb"); err != nil {
		t.Fatal(err)
	}
	first.backoff(ctx, "igdb", "5")
	short, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	if err = second.reserve(short, "igdb"); err != ErrUnavailable {
		t.Fatal("rate limit lost across instances", err)
	}
	if err = second.reserve(ctx, "tmdb"); err != nil {
		t.Fatal("unrelated provider was blocked", err)
	}
}
