//go:build integration

package postgres

import "testing"

func TestNullableDisplayNameMigration(t *testing.T) {
	pool := testSchema(t)
	ctx := t.Context()
	if err := migrate(ctx, pool, migrationsThrough(t, "0008_profile_picture_key.sql")); err != nil {
		t.Fatal(err)
	}

	const existing = `
		INSERT INTO users (email, username, display_name) VALUES
			('auto@example.org', 'QuietCat', NULL),
			('custom@example.org', 'HappyCat', 'Captain'),
			('case@example.org', 'BraveCat', 'bravecat')`
	if _, err := pool.Exec(ctx, existing); err != nil {
		t.Fatal(err)
	}

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	const preserved = `
		SELECT count(*) = 2 FROM users
		WHERE (username = 'HappyCat' AND display_name = 'Captain')
			OR (username = 'BraveCat' AND display_name = 'bravecat')`
	var ok bool
	if err := pool.QueryRow(ctx, preserved).Scan(&ok); err != nil || !ok {
		t.Fatalf("migration changed a custom display name: %v", err)
	}

	const rename = "UPDATE users SET username = 'RenamedCat' WHERE username = 'QuietCat' RETURNING display_name = 'QuietCat'"
	if err := pool.QueryRow(ctx, rename).Scan(&ok); err != nil || !ok {
		t.Fatalf("migration or rename changed the stored username mirror: %v", err)
	}

	const insert = "INSERT INTO users (email) VALUES ('new@example.org') RETURNING display_name IS NULL"
	if err := pool.QueryRow(ctx, insert).Scan(&ok); err != nil || !ok {
		t.Fatalf("email-only insert stored a display name: %v", err)
	}

	const clear = "UPDATE users SET display_name = NULL WHERE username = 'HappyCat' RETURNING display_name IS NULL"
	if err := pool.QueryRow(ctx, clear).Scan(&ok); err != nil || !ok {
		t.Fatalf("could not clear a custom display name: %v", err)
	}
}
