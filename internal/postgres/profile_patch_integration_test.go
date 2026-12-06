//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"

	"did.cat/gapi/internal/registration"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func profileSession(t *testing.T, pool *pgxpool.Pool, token, username string) {
	t.Helper()

	const insert = `
		WITH added AS (
			INSERT INTO users (email, username) VALUES ($1, $2) RETURNING id
		)
		INSERT INTO sessions (token_hash, user_id, expires_at)
		SELECT $3, id, now() + interval '1 hour' FROM added`
	hash := sha256.Sum256([]byte(token))
	if _, err := pool.Exec(t.Context(), insert, strings.ToLower(username)+"@example.org", username, hash[:]); err != nil {
		t.Fatal(err)
	}
}

func TestPatchProfile(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	token := strings.Repeat("a", 43)
	other := strings.Repeat("b", 43)
	profileSession(t, pool, token, "First")
	profileSession(t, pool, other, "Second")

	display, bio := "Name", "Bio"
	updates := []registration.ProfilePatch{{DisplayName: &display}, {Bio: &bio}}
	start := make(chan struct{})
	results := make(chan error, len(updates))
	for _, update := range updates {
		go func() {
			<-start
			_, _, err := store.UpdateProfile(ctx, token, update)
			results <- err
		}()
	}

	close(start)
	for range updates {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}

	user, old, err := store.UpdateProfile(ctx, token, registration.ProfilePatch{})
	if err != nil || old != "" || user.DisplayName != display || user.Bio != bio || user.Username != "First" {
		t.Fatalf("lost a concurrent field edit: %v", err)
	}

	conflict, changed := "sEcOnD", "should roll back"
	bad := strings.Repeat("猫", 65)
	for _, tc := range []struct {
		patch registration.ProfilePatch
		err   error
	}{
		{registration.ProfilePatch{Username: &conflict, Bio: &changed}, registration.ErrUsernameTaken},
		{registration.ProfilePatch{DisplayName: &bad}, registration.ErrInvalidProfile},
	} {
		got, old, err := store.UpdateProfile(ctx, token, tc.patch)
		if !errors.Is(err, tc.err) || got != (registration.User{}) || old != "" {
			t.Fatalf("expected entire patch to fail: %v", err)
		}
	}

	after, err := store.SessionUser(ctx, token)
	if err != nil || after != user {
		t.Fatalf("invalid patch changed account: %v", err)
	}

	unaffected, err := store.SessionUser(ctx, other)
	if err != nil || unaffected.DisplayName != "Second" || unaffected.Bio != "" {
		t.Fatalf("patch changed another account: %v", err)
	}

	if err := store.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.UpdateProfile(ctx, token, updates[0]); !errors.Is(err, registration.ErrToken) {
		t.Fatalf("logged-out session updated profile: %v", err)
	}
}

func TestPatchPicture(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	token := strings.Repeat("a", 43)
	profileSession(t, pool, token, "Picture")

	if _, err := pool.Exec(ctx, "UPDATE users SET profile_picture_url = 'https://example.org/legacy'"); err != nil {
		t.Fatal(err)
	}

	firstKey, firstURL := "first", "https://example.org/first"
	nextKey, nextURL := "next", "https://example.org/next"
	empty := ""
	cases := []struct {
		patch registration.ProfilePatch
		old   string
		url   string
	}{
		{registration.ProfilePatch{PictureURL: &firstURL, PictureKey: &firstKey}, "", firstURL},
		{registration.ProfilePatch{PictureURL: &firstURL, PictureKey: &firstKey}, "", firstURL},
		{registration.ProfilePatch{Bio: &empty}, "", firstURL},
		{registration.ProfilePatch{PictureURL: &nextURL, PictureKey: &nextKey}, firstKey, nextURL},
		{registration.ProfilePatch{PictureURL: &empty}, nextKey, ""},
	}
	for _, tc := range cases {
		user, old, err := store.UpdateProfile(ctx, token, tc.patch)
		if err != nil || old != tc.old {
			t.Fatalf("unexpected managed key after patch: %v", err)
		}

		if tc.url == "" && user.ProfilePictureURL != nil || tc.url != "" && (user.ProfilePictureURL == nil || *user.ProfilePictureURL != tc.url) {
			t.Fatal("unexpected picture URL")
		}
	}

	for _, patch := range []registration.ProfilePatch{{PictureKey: &firstKey}, {PictureURL: &firstURL}, {PictureURL: &empty, PictureKey: &firstKey}} {
		if _, old, err := store.UpdateProfile(ctx, token, patch); !errors.Is(err, registration.ErrInvalidProfile) || old != "" {
			t.Fatalf("accepted inconsistent URL/key: %v", err)
		}
	}
}

func TestProfileCommitFailure(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	token := strings.Repeat("a", 43)
	profileSession(t, pool, token, "Before")

	const setup = `
		UPDATE users SET profile_picture_url = 'https://example.org/before', profile_picture_key = 'before';
		CREATE FUNCTION fail_commit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'test rejection';
		END;
		$$;
		CREATE CONSTRAINT TRIGGER reject_commit AFTER UPDATE ON users DEFERRABLE INITIALLY DEFERRED
			FOR EACH ROW EXECUTE FUNCTION fail_commit()`
	if _, err := pool.Exec(ctx, setup); err != nil {
		t.Fatal(err)
	}

	empty := ""
	patch := registration.ProfilePatch{PictureURL: &empty}
	user, old, err := store.UpdateProfile(ctx, token, patch)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || errors.Is(err, registration.ErrCommitUnknown) || old != "" || user != (registration.User{}) {
		t.Fatalf("definite rollback misclassified: %v", err)
	}

	const stop = `
		CREATE OR REPLACE FUNCTION fail_commit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			PERFORM pg_terminate_backend(pg_backend_pid());
			RETURN NULL;
		END;
		$$`
	if _, err := pool.Exec(ctx, stop); err != nil {
		t.Fatal(err)
	}

	user, old, err = store.UpdateProfile(ctx, token, patch)
	if !errors.Is(err, registration.ErrCommitUnknown) || old != "" || user != (registration.User{}) {
		t.Fatalf("lost commit acknowledgement misclassified: %v", err)
	}
}

func TestProfileSessionExpiresWhileWaiting(t *testing.T) {
	pool, store := registrationStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	token := strings.Repeat("a", 43)
	profileSession(t, pool, token, "Before")

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, "SELECT id FROM sessions FOR UPDATE"); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		display := "After"
		_, _, err := store.UpdateProfile(ctx, token, registration.ProfilePatch{DisplayName: &display})
		done <- err
	}()

	const waiting = "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))"
	for {
		var blocked bool
		if err := pool.QueryRow(ctx, waiting, tx.Conn().PgConn().PID()).Scan(&blocked); err != nil {
			t.Fatal(err)
		}

		if blocked {
			break
		}

		time.Sleep(5 * time.Millisecond)
	}

	if _, err := tx.Exec(ctx, "UPDATE sessions SET expires_at = clock_timestamp()"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if err := <-done; !errors.Is(err, registration.ErrToken) {
		t.Fatalf("profile update survived session invalidation: %v", err)
	}
}
