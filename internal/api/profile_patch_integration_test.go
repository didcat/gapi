//go:build integration

package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"did.cat/gapi/internal/apikey"
	"did.cat/gapi/internal/config"
	"did.cat/gapi/internal/registration"
	"did.cat/gapi/internal/storage"
)

func TestEditProfileHTTP(t *testing.T) {
	const path = "/v1/auth/me"
	const origin = "https://did.cat"
	const public = "https://images.example.org/assets/"
	const external = "https://legacy.example.org/cat.png"

	ctx := t.Context()
	pool := authDatabase(t)
	if _, err := pool.Exec(ctx, "INSERT INTO registration_redirects (pattern) VALUES ($1)", origin+"/app/*"); err != nil {
		t.Fatal(err)
	}

	issue := func(scope string) string {
		t.Helper()

		var key string
		if err := pool.QueryRow(ctx, "SELECT api_key FROM issue_api_key('profile', ARRAY[$1]::text[])", scope).Scan(&key); err != nil {
			t.Fatal("cannot issue scoped API key")
		}

		return key
	}

	registerKey, verifyKey := issue(apikey.AuthRegister), issue(apikey.AuthVerify)
	seed := func(username, token string) {
		t.Helper()

		hash := sha256.Sum256([]byte(token))
		const insert = `
			WITH account AS (
				INSERT INTO users (email, username, bio, profile_picture_url)
				VALUES ($1, $2, 'Before', $3) RETURNING id
			)
			INSERT INTO sessions (token_hash, user_id, expires_at)
			SELECT $4, id, now() + interval '1 hour' FROM account`
		if _, err := pool.Exec(ctx, insert, strings.ToLower(username)+"@example.org", username, external, hash[:]); err != nil {
			t.Fatal(err)
		}
	}

	token, other := strings.Repeat("a", 43), strings.Repeat("b", 43)
	seed("First", token)
	seed("Second", other)

	var mu sync.Mutex
	var fail atomic.Bool
	objects := make(map[string]bool)
	var puts, deletes int
	bucket := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		key, ok := strings.CutPrefix(req.URL.Path, "/pictures/")
		if !ok || !strings.HasPrefix(key, "avatars/") || req.Header.Get("Authorization") == "" {
			t.Error("unexpected storage path or unsigned request")
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		mu.Lock()
		defer mu.Unlock()

		switch req.Method {
		case http.MethodPut:
			if fail.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)

				return
			}

			body, err := io.ReadAll(req.Body)
			if err != nil || !bytes.HasPrefix(body, []byte("\x89PNG")) || req.Header.Get("Content-Type") != "image/png" {
				t.Error("expected a PNG upload")
			}
			objects[key] = true
			puts++

		case http.MethodDelete:
			delete(objects, key)
			deletes++

		default:
			t.Error("unexpected object storage method")
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(bucket.Close)

	pictures := storage.New(config.Storage{
		Endpoint: bucket.URL, Bucket: "pictures", Region: "us-east-1", PublicBaseURL: strings.TrimSuffix(public, "/"),
		AccessKeyID: "local-test", SecretAccessKey: "local-test",
	})
	store := registration.NewStore(pool, time.Minute, time.Minute, time.Hour)
	send := routeClient(t, Routes(pool.Ping, apikey.NewVerifier(pool), NewAuth(config.Auth{}, store, nil, pictures)))

	request := func(req *http.Request, key, bearer string, status int) (http.Header, registration.User) {
		t.Helper()

		req.URL.Path = path
		req.Header.Set("Origin", origin)
		if key != "" {
			req.Header.Set(keyHeader, key)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}

		res, body := send(req)
		if res.StatusCode != status {
			var failure struct{ Error struct{ Code string } }
			_ = json.Unmarshal([]byte(body), &failure)
			t.Fatalf("%s profile: got %d (%s), want %d", req.Method, res.StatusCode, failure.Error.Code, status)
		}

		var reply struct{ Data registration.User }
		if status == http.StatusOK {
			if err := json.Unmarshal([]byte(body), &reply); err != nil || reply.Data.ID < 1 || res.Header.Get("Cache-Control") != "no-store" {
				t.Fatal("expected uncached user profile")
			}
		}

		return res.Header, reply.Data
	}

	preflight := httptest.NewRequest("OPTIONS", path, nil)
	preflight.Header.Set("Access-Control-Request-Method", "PATCH")
	preflight.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type, X-API-Key")
	h, _ := request(preflight, "", "", 204)
	if h.Get("Access-Control-Allow-Origin") != origin || h.Get("Access-Control-Allow-Methods") != "PATCH" || h.Get("Allow") != "GET, PATCH, OPTIONS" {
		t.Fatal("preflight did not allow PATCH from the approved origin")
	}
	for _, header := range []string{"authorization", "content-type", "x-api-key"} {
		if !strings.Contains(strings.ToLower(h.Get("Access-Control-Allow-Headers")), header) {
			t.Fatalf("preflight omitted %s", header)
		}
	}

	h, _ = request(httptest.NewRequest("POST", path, nil), "", "", 405)
	if h.Get("Allow") != "GET, PATCH, OPTIONS" {
		t.Fatal("incorrect allowed methods on profile route")
	}

	request(httptest.NewRequest("GET", path, nil), registerKey, token, 403)
	request(formRequest(t), verifyKey, token, 403)
	request(formRequest(t), "", token, 401)
	request(formRequest(t), registerKey, "", 401)
	request(formRequest(t), registerKey, strings.Repeat("x", 43), 401)

	patch := func(status int, fields ...formField) registration.User {
		t.Helper()

		_, user := request(formRequest(t, fields...), registerKey, token, status)

		return user
	}

	user := patch(200, formField{"display_name", "Cat", false}, formField{"username", "MyCat", false})
	if user.Username != "MyCat" || user.DisplayName != "Cat" || user.Bio != "Before" || user.ProfilePictureURL == nil || *user.ProfilePictureURL != external {
		t.Fatal("partial update changed omitted profile fields")
	}

	patch(400, formField{"username", "", false}, formField{"bio", "rollback", false})
	_, unchanged := request(httptest.NewRequest("GET", path, nil), verifyKey, token, 200)
	if unchanged.DisplayName != "Cat" || unchanged.Bio != "Before" {
		t.Fatal("invalid form changed the profile")
	}

	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	imageField := formField{"profile_picture", imageData.String(), true}

	checkObjects := func(wantPuts, wantDeletes int, url *string) {
		t.Helper()

		mu.Lock()
		defer mu.Unlock()

		if puts != wantPuts || deletes != wantDeletes {
			t.Fatalf("storage calls: %d puts and %d deletes, want %d and %d", puts, deletes, wantPuts, wantDeletes)
		}

		if url == nil {
			if len(objects) != 0 {
				t.Fatal("removed picture still exists")
			}
			return
		}

		key, ok := strings.CutPrefix(*url, public)
		if !ok || len(objects) != 1 || !objects[key] {
			t.Fatal("public picture URL does not identify the sole stored object")
		}
	}

	first := patch(200, imageField)
	if first.DisplayName != "Cat" {
		t.Fatal("omitting display name changed its stored value")
	}
	checkObjects(1, 0, first.ProfilePictureURL)

	patch(409, imageField, formField{"username", "sEcOnD", false})
	checkObjects(2, 1, first.ProfilePictureURL)

	next := patch(200, imageField)
	checkObjects(3, 2, next.ProfilePictureURL)
	if *next.ProfilePictureURL == *first.ProfilePictureURL {
		t.Fatal("replacement reused the old object key")
	}

	fail.Store(true)
	patch(503, imageField, formField{"bio", "lost", false})
	_, persisted := request(httptest.NewRequest("GET", path, nil), verifyKey, token, 200)
	if persisted.Bio != "Before" || persisted.ProfilePictureURL == nil || *persisted.ProfilePictureURL != *next.ProfilePictureURL {
		t.Fatal("failed upload changed the persisted profile")
	}

	mu.Lock()
	deletesBeforeClear := deletes
	mu.Unlock()
	checkObjects(3, deletesBeforeClear, next.ProfilePictureURL)

	cleared := patch(200, formField{"display_name", "", false}, formField{"bio", "", false}, formField{"profile_picture", "", false})
	if cleared.Bio != "" || cleared.ProfilePictureURL != nil || cleared.Username != "MyCat" || cleared.DisplayName != "MyCat" {
		t.Fatal("empty optional fields did not clear the profile")
	}
	checkObjects(3, deletesBeforeClear+1, nil)

	renamed := patch(200, formField{"username", "RenamedCat", false})
	_, current := request(httptest.NewRequest("GET", path, nil), verifyKey, token, 200)
	if renamed.Username != "RenamedCat" || renamed.DisplayName != renamed.Username ||
		current.Username != renamed.Username || current.DisplayName != renamed.Username {
		t.Fatal("cleared display name did not follow the renamed username")
	}

	_, isolated := request(httptest.NewRequest("GET", path, nil), verifyKey, other, 200)
	if isolated.Username != "Second" || isolated.Bio != "Before" || isolated.ProfilePictureURL == nil || *isolated.ProfilePictureURL != external {
		t.Fatal("editing a profile changed another user")
	}

	send = routeClient(t, Routes(pool.Ping, apikey.NewVerifier(pool), NewAuth(config.Auth{}, store, nil, nil)))
	_, edited := request(formRequest(t, formField{"bio", "No bucket", false}), registerKey, other, 200)
	if edited.Bio != "No bucket" || edited.ProfilePictureURL == nil || *edited.ProfilePictureURL != external {
		t.Fatal("text-only update without object storage changed the legacy picture")
	}

	request(formRequest(t, imageField), registerKey, other, 503)
	_, clearedLegacy := request(formRequest(t, formField{"profile_picture", "", false}), registerKey, other, 200)
	if clearedLegacy.ProfilePictureURL != nil || clearedLegacy.Bio != "No bucket" {
		t.Fatal("could not clear a legacy picture with object storage disabled")
	}

}
