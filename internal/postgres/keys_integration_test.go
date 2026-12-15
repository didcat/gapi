//go:build integration

package postgres

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"did.cat/gapi/internal/apikey"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestScopedKeyLifecycle(t *testing.T) {
	pool := testSchema(t)
	ctx := t.Context()
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	const issue = "SELECT api_key, fingerprint FROM issue_api_key($1, ARRAY['metrics:read'])"
	var key, fingerprint string
	if err := pool.QueryRow(ctx, issue, " Testing\t").Scan(&key, &fingerprint); err != nil {
		t.Fatal(err)
	}

	parts := strings.Split(key, ":")
	if len(parts) != 4 || parts[0] != "did" || parts[1] == "" || parts[2] != "testing" {
		t.Fatal("unexpected key descriptor")
	}

	secret, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || len(secret) != 32 {
		t.Fatal("expected 32 random bytes in raw base64url")
	}

	digest := sha256.Sum256([]byte(key))
	if fingerprint != hex.EncodeToString(digest[:]) {
		t.Fatal("fingerprint does not match the complete key")
	}

	verify := apikey.NewVerifier(pool)
	if err := verify(ctx, key, apikey.MetricsRead); err != nil {
		t.Fatal(err)
	}

	if err := verify(ctx, key, "other"); !errors.Is(err, apikey.ErrScope) {
		t.Fatalf("expected insufficient scope, got %v", err)
	}

	if err := verify(ctx, "unknown", apikey.MetricsRead); !errors.Is(err, apikey.ErrInvalid) {
		t.Fatalf("expected an unknown key to be denied, got %v", err)
	}

	if _, err := pool.Exec(ctx, "UPDATE api_keys SET revoked_at = now() WHERE key_hash = decode($1, 'hex')", fingerprint); err != nil {
		t.Fatal(err)
	}

	if err := verify(ctx, key, apikey.MetricsRead); !errors.Is(err, apikey.ErrInvalid) {
		t.Fatalf("expected immediate revocation, got %v", err)
	}

	if _, err := pool.Exec(ctx, issue, "two:parts"); err == nil {
		t.Fatal("issued a key with a delimiter in its purpose")
	}
}

func migrationsThrough(t *testing.T, last string) fstest.MapFS {
	t.Helper()

	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}

	before := fstest.MapFS{}
	for _, entry := range entries {
		path := "migrations/" + entry.Name()
		body, err := migrations.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		before[path] = &fstest.MapFile{Data: body}
		if entry.Name() == last {
			return before
		}
	}

	t.Fatalf("missing migration %q", last)

	return nil
}

func TestScopeRegistry(t *testing.T) {
	pool := testSchema(t)
	ctx := t.Context()
	if err := migrate(ctx, pool, migrationsThrough(t, "0002_issue_api_key.sql")); err != nil {
		t.Fatal(err)
	}

	const issue = "SELECT api_key FROM issue_api_key('registry-test', $1::text[])"
	var existing string
	if err := pool.QueryRow(ctx, issue, []string{apikey.MetricsRead}).Scan(&existing); err != nil {
		t.Fatal(err)
	}

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	verify := apikey.NewVerifier(pool)
	if err := verify(ctx, existing, apikey.MetricsRead); err != nil {
		t.Fatalf("lost an existing grant during migration: %v", err)
	}

	const next = "fixture:read"
	var fk *pgconn.PgError
	_, err := pool.Exec(ctx, issue, []string{apikey.MetricsRead, next})
	if !errors.As(err, &fk) || fk.Code != "23503" {
		t.Fatalf("expected issuance to reject an undefined scope, got %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM api_keys").Scan(&count); err != nil || count != 1 {
		t.Fatalf("rejected issuance left a partial key: count %d, error %v", count, err)
	}

	_, err = pool.Exec(ctx, "UPDATE api_key_scopes SET scope = $1", next)
	if !errors.As(err, &fk) || fk.Code != "23503" {
		t.Fatalf("expected a direct grant to reject an undefined scope, got %v", err)
	}

	if _, err := pool.Exec(ctx, "INSERT INTO api_scopes (name) VALUES ($1)", next); err != nil {
		t.Fatal(err)
	}

	var key string
	if err := pool.QueryRow(ctx, issue, []string{next}).Scan(&key); err != nil {
		t.Fatal(err)
	}

	if err := verify(ctx, key, next); err != nil {
		t.Fatalf("newly defined scope was denied: %v", err)
	}

	if err := pool.QueryRow(ctx, issue, []string{}).Scan(&key); err != nil {
		t.Fatal(err)
	}

	if err := verify(ctx, key, apikey.MetricsRead); !errors.Is(err, apikey.ErrScope) {
		t.Fatalf("expected a valid key with no grants, got %v", err)
	}
}

func TestAuthScopeRegistry(t *testing.T) {
	pool := testSchema(t)
	ctx := t.Context()
	if err := migrate(ctx, pool, migrationsThrough(t, "0004_registration.sql")); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, "INSERT INTO api_scopes (name) VALUES ($1)", apikey.AuthVerify); err != nil {
		t.Fatal(err)
	}

	const issue = "SELECT api_key, fingerprint FROM issue_api_key('scope-test', ARRAY[$1::text])"
	var existing, fingerprint string
	if err := pool.QueryRow(ctx, issue, apikey.MetricsRead).Scan(&existing, &fingerprint); err != nil {
		t.Fatal(err)
	}

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	verify := apikey.NewVerifier(pool)
	if err := verify(ctx, existing, apikey.MetricsRead); err != nil {
		t.Fatalf("existing metrics grant lost: %v", err)
	}

	for _, grant := range []struct{ allow, deny string }{
		{apikey.AuthRegister, apikey.AuthVerify},
		{apikey.AuthVerify, apikey.AuthRegister},
	} {
		if err := verify(ctx, existing, grant.allow); !errors.Is(err, apikey.ErrScope) {
			t.Fatalf("existing key gained %s: %v", grant.allow, err)
		}

		var key string
		if err := pool.QueryRow(ctx, issue, grant.allow).Scan(&key, &fingerprint); err != nil {
			t.Fatal(err)
		}

		if err := verify(ctx, key, grant.allow); err != nil {
			t.Fatalf("expected %s: %v", grant.allow, err)
		}
		if err := verify(ctx, key, grant.deny); !errors.Is(err, apikey.ErrScope) {
			t.Fatalf("single-scope key gained %s: %v", grant.deny, err)
		}

		if _, err := pool.Exec(ctx, "UPDATE api_keys SET revoked_at = now() WHERE key_hash = decode($1, 'hex')", fingerprint); err != nil {
			t.Fatal(err)
		}

		if err := verify(ctx, key, grant.allow); !errors.Is(err, apikey.ErrInvalid) {
			t.Fatalf("expected revoked key to lose %s: %v", grant.allow, err)
		}
	}
}
