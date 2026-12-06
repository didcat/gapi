//go:build integration

package postgres

import "testing"

func TestRegistrationOrigins(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	allowRegistration(t, pool)

	const origin = "https://did.cat"
	if allowed, err := store.AllowsOrigin(ctx, origin); err != nil || !allowed {
		t.Fatalf("callback origin denied: %v", err)
	}

	if allowed, err := store.AllowsOrigin(ctx, "https://did.cat:8443"); err != nil || allowed {
		t.Fatalf("unexpected origin accepted: %v", err)
	}

	if _, err := pool.Exec(ctx, "DELETE FROM registration_redirects"); err != nil {
		t.Fatal(err)
	}

	if allowed, err := store.AllowsOrigin(ctx, origin); err != nil || allowed {
		t.Fatalf("revoked origin accepted: %v", err)
	}
}
