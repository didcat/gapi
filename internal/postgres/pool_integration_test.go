//go:build integration

package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"did.cat/gapi/internal/config"
)

func TestPostgresPool(t *testing.T) {
	dsn := os.Getenv("GAPI_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("set GAPI_TEST_DATABASE_URL to a disposable PostgreSQL instance")
	}

	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("PORT", "8080")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}

	cfg.Database.MaxConns = 1
	cfg.Database.MinConns = 0
	cfg.Database.MinIdleConns = 0

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	pool, err := Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal("cannot acquire the initial connection")
	}
	defer conn.Release()

	pid := conn.Conn().PgConn().PID()
	wait, stop := context.WithTimeout(ctx, 50*time.Millisecond)
	defer stop()

	if err := pool.Ping(wait); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("expected acquisition to time out while the only connection was held")
	}

	conn.Release()

	var reused uint32
	if err := pool.QueryRow(ctx, "select pg_backend_pid()").Scan(&reused); err != nil {
		t.Fatal("cannot query the released connection")
	}

	if reused != pid {
		t.Fatalf("expected backend %d to be reused, got %d", pid, reused)
	}
}
