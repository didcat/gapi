//go:build integration

package postgres

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"did.cat/gapi/internal/apikey"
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
