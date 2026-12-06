//go:build integration

package postgres

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testSchema(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("GAPI_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("set GAPI_TEST_DATABASE_URL to a disposable PostgreSQL instance")
	}

	ctx := t.Context()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	schema := pgx.Identifier{"gapi_test_" + strings.ToLower(rand.Text())}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})

	cfg := admin.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ", public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	return pool
}

func TestConcurrentMigrations(t *testing.T) {
	pool := testSchema(t)
	ctx := t.Context()
	results := make(chan error, 2)

	for range cap(results) {
		go func() { results <- Migrate(ctx, pool) }()
	}

	for range cap(results) {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}

	var count int
	err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations WHERE version = '0001_api_keys.sql'").Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("expected one recorded migration, got %d: %v", count, err)
	}

	if _, err := pool.Exec(ctx, "SELECT k.key_hash, k.revoked_at, s.scope FROM api_keys AS k LEFT JOIN api_key_scopes AS s USING (key_hash)"); err != nil {
		t.Fatal(err)
	}
}

func TestOptionalProfilePictureMigration(t *testing.T) {
	pool := testSchema(t)
	ctx := t.Context()

	if err := migrate(ctx, pool, migrationsThrough(t, "0005_auth_scopes.sql")); err != nil {
		t.Fatal(err)
	}

	const insert = "INSERT INTO users (email) VALUES ($1)"
	if _, err := pool.Exec(ctx, insert, "existing@example.org"); err != nil {
		t.Fatal(err)
	}

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, insert, "new@example.org"); err != nil {
		t.Fatal(err)
	}

	var count int
	err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE profile_picture_url IS NULL").Scan(&count)
	if err != nil || count != 2 {
		t.Fatalf("expected both users to have no profile picture, got %d: %v", count, err)
	}
}

func TestFailedMigrationRetriesAtomically(t *testing.T) {
	pool := testSchema(t)
	ctx := t.Context()
	files := fstest.MapFS{
		"migrations/0001.sql": {Data: []byte("CREATE TABLE sample (value integer PRIMARY KEY)")},
		"migrations/0002.sql": {Data: []byte("INSERT INTO sample VALUES (1), (1)")},
	}

	if err := migrate(ctx, pool, files); err == nil || !strings.Contains(err.Error(), "0002.sql") {
		t.Fatalf("expected the failing migration to be identified, got %v", err)
	}

	var empty bool
	err := pool.QueryRow(ctx, "SELECT to_regclass(current_schema() || '.schema_migrations') IS NULL AND to_regclass(current_schema() || '.sample') IS NULL").Scan(&empty)
	if err != nil || !empty {
		t.Fatalf("failed migrations left partial state: %v", err)
	}

	files["migrations/0002.sql"].Data = []byte("INSERT INTO sample VALUES (1)")
	if err := migrate(ctx, pool, files); err != nil {
		t.Fatal(err)
	}

	if err := migrate(ctx, pool, files); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM sample").Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected one inserted row after retry, got %d: %v", count, err)
	}
}
