package postgres

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOpenRejectsFailedConnection(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://localhost/gapi?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}

	cfg.ConnConfig.DialFunc = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("private connection details")
	}

	pool, err := Open(t.Context(), cfg)
	if err == nil || pool != nil || strings.Contains(err.Error(), "private") {
		t.Fatal("expected a redacted connection error and no pool")
	}
}

func TestOpenCancelsPendingConnection(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://127.0.0.1/gapi?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	cfg.ConnConfig.DialFunc = func(ctx context.Context, _, _ string) (net.Conn, error) {
		close(started)
		<-ctx.Done()

		return nil, ctx.Err()
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := Open(ctx, cfg)
		done <- err
	}()

	select {
	case <-started:
		cancel()
	case <-time.After(3 * time.Second):
		t.Fatal("connection attempt did not start")
	}

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("connection attempt did not stop")
	}
}
