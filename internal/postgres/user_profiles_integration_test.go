//go:build integration

package postgres

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestUserProfileMigration(t *testing.T) {
	pool := testSchema(t)
	ctx := t.Context()
	if err := migrate(ctx, pool, migrationsThrough(t, "0006_user_profile_picture.sql")); err != nil {
		t.Fatal(err)
	}

	const before = `
		INSERT INTO users (email) SELECT 'old' || n || '@example.org' FROM generate_series(1, 4) AS n;
		INSERT INTO registration_requests (token_hash, email, redirect_url, expires_at)
			VALUES (sha256('request'), 'pending@example.org', 'https://did.cat/', now() + interval '1 hour');
		CREATE FUNCTION repeat_random_sequence() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			PERFORM setseed(0.5);
			RETURN NULL;
		END;
		$$;
		CREATE TRIGGER force_backfill_collisions AFTER UPDATE ON users FOR EACH ROW
			EXECUTE FUNCTION repeat_random_sequence()`
	if _, err := pool.Exec(ctx, before); err != nil {
		t.Fatal(err)
	}

	if err := migrate(ctx, pool, migrationsThrough(t, "0007_user_profiles.sql")); err != nil {
		t.Fatal(err)
	}

	const insert = "INSERT INTO users (email) VALUES ('new@example.org')"
	if _, err := pool.Exec(ctx, insert); err != nil {
		t.Fatal(err)
	}

	var valid bool
	const check = `
		SELECT count(DISTINCT username) = 5 AND
			bool_and(username ~ '^(brave|clever|happy|quiet)[a-z]+[a-z0-9]{6}$' AND display_name = username AND bio = '')
			AND (SELECT locale = 'en' FROM registration_requests)
		FROM users`
	if err := pool.QueryRow(ctx, check).Scan(&valid); err != nil || !valid {
		t.Fatalf("expected English profiles and pending request after migration: %v", err)
	}

	for locale, adjectives := range map[string]string{
		"pt": "bravo|esperto|feliz|quieto",
		"ca": "valent|eixerit|content|tranquil",
	} {
		pattern := "^(" + adjectives + ")[a-z]+[a-z0-9]{6}$"
		if err := pool.QueryRow(ctx, "SELECT generate_username($1) ~ $2", locale, pattern).Scan(&valid); err != nil || !valid {
			t.Fatalf("generator failed for %s: %v", locale, err)
		}
	}
}

func TestUserProfileConstraints(t *testing.T) {
	pool := testSchema(t)
	ctx := t.Context()
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	var username string
	var display *string
	const insert = `
		INSERT INTO users (email, username) VALUES ('profile@example.org', 'Ca7')
		RETURNING username, display_name`
	if err := pool.QueryRow(ctx, insert).Scan(&username, &display); err != nil || username != "Ca7" || display != nil {
		t.Fatalf("expected original username case and no stored display name: %v", err)
	}

	reject := func(code, sql string, args ...any) {
		t.Helper()

		_, err := pool.Exec(ctx, sql, args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code {
			t.Fatalf("expected SQLSTATE %s, got %v", code, err)
		}
	}

	reject("23505", "INSERT INTO users (email, username) VALUES ('another@example.org', 'ca7')")

	const update = "UPDATE users SET username = $1, display_name = $2, bio = $3"
	if _, err := pool.Exec(ctx, update, strings.Repeat("A", 32), strings.Repeat("猫", 64), strings.Repeat("猫", 500)); err != nil {
		t.Fatal(err)
	}

	for _, invalid := range []string{"ab", "cat9!", "cat9\n", "猫猫猫", strings.Repeat("x", 33)} {
		reject("23514", update, invalid, "Cat", "")
	}
	reject("23514", update, "cat", "", "")
	reject("23514", update, "cat", strings.Repeat("猫", 65), "")
	reject("23514", update, "cat", "Cat", strings.Repeat("猫", 501))
	reject("23502", update, nil, "Cat", "")
	if _, err := pool.Exec(ctx, update, "cat", nil, ""); err != nil {
		t.Fatalf("could not clear display name: %v", err)
	}
	reject("23502", update, "cat", "Cat", nil)
}
