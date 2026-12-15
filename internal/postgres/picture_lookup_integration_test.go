//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"did.cat/gapi/internal/registration"
)

func TestProfilePictureLookup(t *testing.T) {
	pool, store := registrationStore(t)
	ctx := t.Context()
	token, other := strings.Repeat("a", 43), strings.Repeat("b", 43)
	profileSession(t, pool, token, "Picture")
	profileSession(t, pool, other, "External")
	allowRegistration(t, pool)

	const storedURL = "https://old.example.org/first.png"
	const storedKey = "avatars/1/0123456789abcdef0123456789abcdef.png"
	const seed = `
		UPDATE users SET profile_picture_url = $1,
			profile_picture_key = CASE WHEN username = 'Picture' THEN $2::text END`
	if _, err := pool.Exec(ctx, seed, storedURL, storedKey); err != nil {
		t.Fatal(err)
	}

	check := func(id int64, key string, want bool) {
		t.Helper()

		found, err := store.HasProfilePicture(ctx, id, key)
		if err != nil || found != want {
			t.Fatalf("expected current picture association %v: %v", want, err)
		}
	}

	current, err := store.SessionUser(ctx, token)
	if err != nil || current.ProfilePictureKey != storedKey || current.ProfilePictureURL == nil || *current.ProfilePictureURL != storedURL {
		t.Fatalf("could not read existing managed picture: %v", err)
	}
	check(current.ID, storedKey, true)

	external, err := store.SessionUser(ctx, other)
	if err != nil || external.ProfilePictureKey != "" || external.ProfilePictureURL == nil || *external.ProfilePictureURL != storedURL {
		t.Fatalf("legacy external picture changed: %v", err)
	}
	check(external.ID, storedKey, false)
	check(external.ID, "", false)

	verification, err := store.Start(ctx, current.Email, callback, "en")
	if err != nil {
		t.Fatal(err)
	}

	location, err := store.Verify(ctx, verification)
	if err != nil {
		t.Fatal(err)
	}

	target, err := url.Parse(location)
	if err != nil {
		t.Fatal("invalid callback")
	}

	session, err := store.Exchange(ctx, target.Query().Get("token"))
	if err != nil || session.User.ProfilePictureKey != storedKey || session.User.ProfilePictureURL == nil || *session.User.ProfilePictureURL != storedURL {
		t.Fatalf("exchange lost managed picture information: %v", err)
	}

	wire, err := json.Marshal(session.User)
	if err != nil || strings.Contains(string(wire), storedKey) {
		t.Fatal("internal picture key must be excluded from JSON")
	}

	key, picture := "avatars/1/abcdef0123456789abcdef0123456789.png", "https://new.example.org/next.png"
	user, _, err := store.UpdateProfile(ctx, token, registration.ProfilePatch{PictureKey: &key, PictureURL: &picture})
	if err != nil || user.ProfilePictureKey != key || user.ProfilePictureURL == nil || *user.ProfilePictureURL != picture {
		t.Fatalf("replacement lost managed picture information: %v", err)
	}
	check(current.ID, storedKey, false)
	check(current.ID, key, true)

	empty := ""
	user, _, err = store.UpdateProfile(ctx, token, registration.ProfilePatch{PictureURL: &empty})
	if err != nil || user.ProfilePictureKey != "" || user.ProfilePictureURL != nil {
		t.Fatalf("cleared picture still has a stored key or URL: %v", err)
	}
	check(current.ID, key, false)

	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if found, err := store.HasProfilePicture(stopped, current.ID, key); found || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled lookup to propagate: %v", err)
	}
}
