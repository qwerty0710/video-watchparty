package core

import (
	"context"
	"github.com/adithya/watchparty/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
)

func TestPostgresSchemaInvariants(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required: dedicated migrated PostgreSQL integration database")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	if e = db.Migrate(ctx, pool); e != nil {
		t.Fatal(e)
	}
	var indexes int
	if e = pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE indexname IN ('one_open_playback_segment','invitation_claim_unique')`).Scan(&indexes); e != nil || indexes != 2 {
		t.Fatalf("required uniqueness guards: %d %v", indexes, e)
	}
	var current bool
	if e = pool.QueryRow(ctx, `SELECT app_now() IS NOT NULL`).Scan(&current); e != nil || !current {
		t.Fatal("authoritative clock", e)
	}
}
