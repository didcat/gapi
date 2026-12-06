//go:build integration

package postgres

import (
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"did.cat/gapi/internal/registration"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	registrationEmail = "tester@example.org"
	callback          = "https://did.cat/registration/app/accept?state=test"
	pattern           = "https://did.cat/registration/*/accept"
)

func registrationStore(t *testing.T) (*pgxpool.Pool, *registration.Store) {
	t.Helper()

	pool := testSchema(t)
	if err := Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}

	return pool, registration.NewStore(pool, 10*time.Minute, time.Minute, time.Hour)
}

func allowRegistration(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	if _, err := pool.Exec(t.Context(), "INSERT INTO registration_redirects (pattern) VALUES ($1)", pattern); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrationRequests(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()

	if _, err := store.Start(ctx, registrationEmail, callback); !errors.Is(err, registration.ErrRedirect) {
		t.Fatalf("empty allowlist accepted registration: %v", err)
	}

	allowRegistration(t, pool)
	first, err := store.Start(ctx, registrationEmail, callback)
	if err != nil {
		t.Fatal(err)
	}

	second, err := store.Start(ctx, registrationEmail, callback)
	if err != nil || first == second {
		t.Fatalf("expected fresh token for retry: %v", err)
	}

	if err := store.Discard(ctx, first); err != nil {
		t.Fatal(err)
	}

	hash := sha256.Sum256([]byte(second))
	var unchanged bool
	const check = `
		SELECT NOT EXISTS (SELECT 1 FROM users) AND
			(SELECT count(*) = 1 FROM registration_requests) AND
			EXISTS (SELECT 1 FROM registration_requests WHERE token_hash = $1 AND email = $2
				AND redirect_url = $3 AND expires_at > now())`
	if err := pool.QueryRow(ctx, check, hash[:], registrationEmail, callback).Scan(&unchanged); err != nil || !unchanged {
		t.Fatalf("retry did not leave one hashed request and zero users: %v", err)
	}
}

func TestRegistrationAllowlistHosts(t *testing.T) {
	pool, _ := registrationStore(t)
	ctx := t.Context()

	const insert = "INSERT INTO registration_redirects (pattern) VALUES ($1)"
	for _, allowed := range []string{"https://did.cat/*", "https://app.dev.did.cat:8080/registration/*/accept"} {
		if _, err := pool.Exec(ctx, insert, allowed); err != nil {
			t.Fatalf("failed to store approved host: %v", err)
		}
	}

	for _, denied := range []string{"http://did.cat/*", "https://did.cat.example.org/*", "https://did.cat@example.org/*", "https://*.did.cat/*", "https://localhost/*"} {
		if _, err := pool.Exec(ctx, insert, denied); err == nil {
			t.Fatal("accepted a pattern outside approved HTTPS hosts")
		}
	}
}
