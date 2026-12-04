package main

import (
	"context"
	"net/url"
	"testing"
	"time"
)

func TestStartupRequiresPostgres(t *testing.T) {
	params := url.Values{"host": {t.TempDir()}, "sslmode": {"disable"}}
	t.Setenv("DATABASE_URL", "postgres://localhost/gapi?"+params.Encode())
	t.Setenv("PORT", "8080")

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	if err := run(ctx); err == nil || err.Error() != "cannot connect to PostgreSQL" {
		t.Fatal("expected startup to fail on the missing PostgreSQL socket")
	}
}
