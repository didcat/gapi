//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"did.cat/gapi/internal/registration"
)

func TestRegistrationRedemption(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	allowRegistration(t, pool)

	token, err := store.Start(ctx, registrationEmail, callback, "en")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, "DELETE FROM registration_redirects"); err != nil {
		t.Fatal(err)
	}

	if location, err := store.Verify(ctx, token); !errors.Is(err, registration.ErrRedirect) || location != "" {
		t.Fatalf("expected revoked redirect to fail: %v", err)
	}

	allowRegistration(t, pool)
	location := redeemOnce(t, func() (string, error) { return store.Verify(ctx, token) })
	target, err := url.Parse(location)
	if err != nil || target.Query().Get("state") != "test" || target.Query().Get("token") == "" {
		t.Fatal("expected persisted callback with exchange token")
	}

	var user registration.User
	const profile = "SELECT id, email, verified_at, username, coalesce(display_name, username), bio FROM users WHERE email = $1"
	row := pool.QueryRow(ctx, profile, registrationEmail)
	if err := row.Scan(&user.ID, &user.Email, &user.VerifiedAt, &user.Username, &user.DisplayName, &user.Bio); err != nil {
		t.Fatal(err)
	}

	exchange := target.Query().Get("token")
	bearer := redeemOnce(t, func() (string, error) {
		session, err := store.Exchange(ctx, exchange)
		if err == nil && session.User != user {
			t.Error("session did not identify its verified user")
		}
		if err == nil && !session.ExpiresAt.After(time.Now()) {
			t.Error("expected an active session")
		}

		return session.Token, err
	})

	hash := sha256.Sum256([]byte(bearer))
	var persisted bool
	const check = `
		SELECT EXISTS (SELECT 1 FROM sessions JOIN users ON sessions.user_id = users.id
			WHERE token_hash = $1 AND exchange_hash IS NULL AND users.email = $2
				AND verified_at <= now()) AND NOT EXISTS (SELECT 1 FROM registration_requests)`
	if err := pool.QueryRow(ctx, check, hash[:], registrationEmail).Scan(&persisted); err != nil || !persisted {
		t.Fatalf("expected one verified account with exchanged session: %v", err)
	}

	token, err = store.Start(ctx, registrationEmail, callback, "en")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Verify(ctx, token); err != nil {
		t.Fatal(err)
	}

	var users, sessions int
	const counts = "SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM sessions)"
	if err := pool.QueryRow(ctx, counts).Scan(&users, &sessions); err != nil || users != 1 || sessions != 2 {
		t.Fatalf("expected another session for the same user, got %d users and %d sessions: %v", users, sessions, err)
	}
}

func redeemOnce(t *testing.T, redeem func() (string, error)) string {
	t.Helper()

	type result struct {
		token string
		err   error
	}

	start := make(chan struct{})
	results := make(chan result, 4)
	for range cap(results) {
		go func() {
			<-start
			value, err := redeem()
			results <- result{value, err}
		}()
	}

	close(start)

	var winner string
	for range cap(results) {
		got := <-results
		if got.err == nil && winner == "" && got.token != "" {
			winner = got.token
			continue
		}

		if !errors.Is(got.err, registration.ErrToken) || got.token != "" {
			t.Fatalf("expected exactly one successful redemption: %v", got.err)
		}
	}

	if winner == "" {
		t.Fatal("expected a successful redemption")
	}

	return winner
}

func TestRegistrationExpiry(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	allowRegistration(t, pool)

	token, err := store.Start(ctx, registrationEmail, callback, "en")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, "UPDATE registration_requests SET expires_at = clock_timestamp()"); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Verify(ctx, token); !errors.Is(err, registration.ErrToken) {
		t.Fatalf("accepted expired verification link: %v", err)
	}

	var empty bool
	const check = "SELECT NOT EXISTS (SELECT 1 FROM sessions) AND NOT EXISTS (SELECT 1 FROM users)"
	if err := pool.QueryRow(ctx, check).Scan(&empty); err != nil || !empty {
		t.Fatalf("expired registration created account or session: %v", err)
	}

	for _, sql := range []string{
		"UPDATE sessions SET exchange_expires_at = clock_timestamp()",
		"UPDATE sessions SET expires_at = clock_timestamp()",
	} {
		token, err := store.Start(ctx, registrationEmail, callback, "en")
		if err != nil {
			t.Fatal(err)
		}

		location, err := store.Verify(ctx, token)
		if err != nil {
			t.Fatal(err)
		}

		target, err := url.Parse(location)
		if err != nil {
			t.Fatal("invalid callback")
		}

		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}

		if _, err := store.Exchange(ctx, target.Query().Get("token")); !errors.Is(err, registration.ErrToken) {
			t.Fatalf("accepted exchange after expiry: %v", err)
		}
	}
}

func TestRegistrationRollsBackFailedSession(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	allowRegistration(t, pool)

	token, err := store.Start(ctx, registrationEmail, callback, "en")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, "ALTER TABLE sessions ADD CONSTRAINT block_session CHECK (false)"); err != nil {
		t.Fatal(err)
	}

	if location, err := store.Verify(ctx, token); err == nil || location != "" {
		t.Fatal("failed session creation must reject verification")
	}

	var untouched bool
	const check = "SELECT NOT EXISTS (SELECT 1 FROM users) AND (SELECT count(*) = 1 FROM registration_requests)"
	if err := pool.QueryRow(ctx, check).Scan(&untouched); err != nil || !untouched {
		t.Fatalf("failed session creation partially verified the user: %v", err)
	}

	if _, err := pool.Exec(ctx, "ALTER TABLE sessions DROP CONSTRAINT block_session"); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Verify(ctx, token); err != nil {
		t.Fatalf("expected retry to succeed: %v", err)
	}
}

func TestSessionUser(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	allowRegistration(t, pool)

	reject := func(token string) {
		t.Helper()

		user, err := store.SessionUser(ctx, token)
		if !errors.Is(err, registration.ErrToken) || user != (registration.User{}) {
			t.Fatalf("expected invalid session credential: %v", err)
		}
	}

	verification, err := store.Start(ctx, registrationEmail, callback, "en")
	if err != nil {
		t.Fatal(err)
	}

	reject("")
	reject(verification)

	location, err := store.Verify(ctx, verification)
	if err != nil {
		t.Fatal(err)
	}

	target, err := url.Parse(location)
	if err != nil {
		t.Fatal("invalid callback")
	}

	exchange := target.Query().Get("token")
	reject(exchange)

	session, err := store.Exchange(ctx, exchange)
	if err != nil {
		t.Fatal(err)
	}

	otherToken := strings.Repeat("B", 43)
	otherHash := sha256.Sum256([]byte(otherToken))
	const otherEmail = "second@example.org"
	const addOther = `
		WITH new_user AS (INSERT INTO users (email) VALUES ($1) RETURNING id)
		INSERT INTO sessions (user_id, token_hash, expires_at)
		SELECT id, $2, now() + interval '1 hour' FROM new_user`
	if _, err := pool.Exec(ctx, addOther, otherEmail, otherHash[:]); err != nil {
		t.Fatal(err)
	}

	reject(strings.Repeat("A", 43))

	other, err := store.SessionUser(ctx, otherToken)
	if err != nil || other.Email != otherEmail || other.ID == session.User.ID {
		t.Fatalf("session returned the wrong account: %v", err)
	}

	want := session.User
	want.Email = "updated@example.org"
	if _, err := pool.Exec(ctx, "UPDATE users SET email = $1 WHERE id = $2", want.Email, want.ID); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		got, err := store.SessionUser(ctx, session.Token)
		if err != nil || got != want {
			t.Fatalf("expected current verified user on repeated lookup: %v", err)
		}
	}

	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.SessionUser(stopped, session.Token); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled query to propagate: %v", err)
	}

	if _, err := pool.Exec(ctx, "UPDATE sessions SET expires_at = clock_timestamp() WHERE user_id = $1", want.ID); err != nil {
		t.Fatal(err)
	}

	reject(session.Token)
}

func TestLogout(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	allowRegistration(t, pool)

	reject := func(token string) {
		t.Helper()

		if err := store.Logout(ctx, token); !errors.Is(err, registration.ErrToken) {
			t.Fatalf("expected logout to reject the credential: %v", err)
		}
	}

	openSession := func() registration.Session {
		t.Helper()

		token, err := store.Start(ctx, registrationEmail, callback, "en")
		if err != nil {
			t.Fatal(err)
		}
		reject(token)

		location, err := store.Verify(ctx, token)
		if err != nil {
			t.Fatal(err)
		}

		target, err := url.Parse(location)
		if err != nil {
			t.Fatal("invalid callback")
		}

		exchange := target.Query().Get("token")
		reject(exchange)

		session, err := store.Exchange(ctx, exchange)
		if err != nil {
			t.Fatal(err)
		}

		return session
	}

	current := openSession()
	other := openSession()
	reject("")
	reject(strings.Repeat("A", 43))

	start := make(chan struct{})
	results := make(chan error, 2)
	for range cap(results) {
		go func() {
			<-start
			results <- store.Logout(ctx, current.Token)
		}()
	}

	close(start)

	var successes int
	for range cap(results) {
		if err := <-results; err == nil {
			successes++
		} else if !errors.Is(err, registration.ErrToken) {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatalf("expected one successful logout, got %d", successes)
	}

	if _, err := store.SessionUser(ctx, current.Token); !errors.Is(err, registration.ErrToken) {
		t.Fatalf("logged-out session still identifies its user: %v", err)
	}

	if user, err := store.SessionUser(ctx, other.Token); err != nil || user != current.User {
		t.Fatalf("logout affected another session belonging to the user: %v", err)
	}

	if _, err := pool.Exec(ctx, "UPDATE sessions SET expires_at = clock_timestamp()"); err != nil {
		t.Fatal(err)
	}

	reject(other.Token)
}
