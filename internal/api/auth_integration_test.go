//go:build integration

package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"did.cat/gapi/internal/apikey"
	"did.cat/gapi/internal/config"
	"did.cat/gapi/internal/email"
	"did.cat/gapi/internal/postgres"
	"did.cat/gapi/internal/registration"
	"did.cat/gapi/internal/server"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func authDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()

	ctx := t.Context()
	dsn := os.Getenv("GAPI_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("set GAPI_TEST_DATABASE_URL to a disposable PostgreSQL instance")
	}

	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("cannot configure test database")
	}
	t.Cleanup(admin.Close)

	schema := pgx.Identifier{"gapi_auth_" + strings.ToLower(rand.Text())}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})

	cfg := admin.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ", public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("cannot configure test schema")
	}
	t.Cleanup(pool.Close)

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	return pool
}

func TestScopedRegistrationFlow(t *testing.T) {
	const origin = "https://did.cat"
	const callback = origin + "/app/accept?state=test"
	const address = "subscriber@example.org"
	const picture = "https://images.example.org/subscriber.jpg"
	const register = "/v1/auth/register"
	const exchange = "/v1/auth/exchange"
	const me = "/v1/auth/me"
	const logout = "/v1/auth/logout"
	const payload = `{"email":"` + address + `","redirect_url":"` + callback + `","locale":"ca"}`

	ctx := t.Context()
	pool := authDatabase(t)
	if _, err := pool.Exec(ctx, "INSERT INTO registration_redirects (pattern) VALUES ($1)", origin+"/app/*"); err != nil {
		t.Fatal(err)
	}

	issue := func(scope string) (string, string) {
		t.Helper()

		const sql = "SELECT api_key, fingerprint FROM issue_api_key('auth-flow', ARRAY[$1]::text[])"
		var key, fingerprint string
		if err := pool.QueryRow(ctx, sql, scope).Scan(&key, &fingerprint); err != nil {
			t.Fatal("cannot issue scoped test key")
		}

		return key, fingerprint
	}

	registerKey, _ := issue("auth:register")
	verifyKey, _ := issue("auth:verify")
	revoked, fingerprint := issue("auth:verify")

	const revoke = "UPDATE api_keys SET revoked_at = now() WHERE key_hash = decode($1, 'hex')"
	tag, err := pool.Exec(ctx, revoke, fingerprint)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("cannot revoke test key")
	}

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.Auth{
		Origin: "https://api.did.cat", VerificationTTL: time.Minute, ExchangeTTL: time.Minute,
		SessionTTL: time.Hour, DefaultLocale: "pt", ResendKey: "test", Sender: "no-reply@example.org",
	}

	messages := make(chan email.Message, 4)
	var attempted atomic.Bool
	send := func(_ context.Context, to string, msg email.Message) error {
		if to != address {
			t.Error("unexpected email recipient")
		}

		messages <- msg
		if !attempted.Swap(true) {
			return errors.New("temporary delivery failure")
		}

		return nil
	}

	store := registration.NewStore(pool, cfg.VerificationTTL, cfg.ExchangeTTL, cfg.SessionTTL)
	routes := Routes(pool.Ping, apikey.NewVerifier(pool), NewAuth(cfg, store, send, nil))
	run, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- server.Serve(run, ln, time.Second, routes) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	client := http.Client{
		Transport: &http.Transport{}, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	t.Cleanup(client.CloseIdleConnections)

	request := func(method, path, body string, headers http.Header, status int) (http.Header, string) {
		t.Helper()

		req, err := http.NewRequestWithContext(ctx, method, "http://"+ln.Addr().String()+path, strings.NewReader(body))
		if err != nil {
			t.Fatal("invalid test request")
		}

		req.Header = headers

		res, err := client.Do(req)
		if err != nil {
			t.Fatal("registration HTTP transport failed")
		}
		defer res.Body.Close()

		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			var failure struct{ Error struct{ Code string } }
			_ = json.Unmarshal(data, &failure)
			t.Fatalf("%s %s: got %d (%s), want %d", method, req.URL.Path, res.StatusCode, failure.Error.Code, status)
		}

		if method == http.MethodPost && res.Header.Get("Access-Control-Allow-Origin") != origin {
			t.Fatal("approved callback origin missing from CORS response")
		}

		return res.Header, string(data)
	}

	post := func(path, body, key string, status int) (http.Header, string) {
		t.Helper()

		headers := http.Header{"Content-Type": {"application/json"}, "Origin": {origin}}
		if key != "" {
			headers.Set(keyHeader, key)
		}

		return request("POST", path, body, headers, status)
	}

	preflight := func(path, method, headers string, status int) http.Header {
		t.Helper()

		res, _ := request("OPTIONS", path, "", http.Header{
			"Origin":                         {origin},
			"Access-Control-Request-Method":  {method},
			"Access-Control-Request-Headers": {headers},
		}, status)

		return res
	}

	links := regexp.MustCompile(`https://[^()\s]+`)
	verifyPath := func(locale string) string {
		t.Helper()

		var msg email.Message
		select {
		case msg = <-messages:
		default:
			t.Fatal("missing registration email")
		}

		link := links.FindString(msg.Text)
		u, err := url.Parse(link)
		if err != nil || u.Scheme+"://"+u.Host != cfg.Origin || u.Path != "/v1/auth/verify" || u.Query().Get("token") == "" {
			t.Fatal("expected the configured API verification link")
		}
		if !strings.Contains(msg.HTML, link) || !strings.Contains(msg.HTML, `lang="`+locale+`"`) {
			t.Fatal("expected the same verification link in the localized HTML email")
		}

		return u.RequestURI()
	}

	for _, path := range []string{register, exchange} {
		header := preflight(path, "POST", "Content-Type, X-API-Key", 204)
		if header.Get("Access-Control-Allow-Origin") != origin || !strings.Contains(header.Get("Access-Control-Allow-Headers"), keyHeader) {
			t.Fatal("preflight did not allow the client key header")
		}
	}

	post(register, payload, "", 401)
	post(register, payload, verifyKey, 403)
	post(register, payload, registerKey, 503)
	failed := verifyPath("ca")
	_, denied := request("GET", failed, "", nil, 400)
	if !strings.Contains(denied, `"code":"invalid_token"`) {
		t.Fatal("expected the undelivered link to be invalid")
	}

	_, first := post(register, payload, registerKey, 202)
	path := verifyPath("ca")
	request("HEAD", path, "", nil, 405)
	header, _ := request("GET", path, "", nil, 303)
	if header.Get("Cache-Control") != "no-store" || header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("verification response lacks cache or referrer protection")
	}
	u, err := url.Parse(header.Get("Location"))
	if err != nil || u.Scheme+"://"+u.Host+u.Path != origin+"/app/accept" || u.Query().Get("state") != "test" || u.Query().Get("token") == "" {
		t.Fatal("invalid approved callback or missing exchange token")
	}
	request("GET", path, "", nil, 400)

	const setPicture = "UPDATE users SET profile_picture_url = $1 WHERE email = $2"
	if tag, err := pool.Exec(ctx, setPicture, picture, address); err != nil || tag.RowsAffected() != 1 {
		t.Fatal("cannot set the verified user's profile picture")
	}

	body := `{"token":"` + u.Query().Get("token") + `"}`
	post(exchange, body, "", 401)
	post(exchange, body, registerKey, 403)
	post(exchange, body, revoked, 401)
	type user struct {
		ID                int64           `json:"id"`
		Email             string          `json:"email"`
		VerifiedAt        time.Time       `json:"verified_at"`
		Username          string          `json:"username"`
		DisplayName       string          `json:"display_name"`
		Bio               *string         `json:"bio"`
		ProfilePictureURL json.RawMessage `json:"profile_picture_url"`
	}

	type session struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
		User      user      `json:"user"`
	}

	exchangeToken := func(body string) session {
		t.Helper()

		_, data := post(exchange, body, verifyKey, 200)
		var result struct {
			Data session `json:"data"`
		}
		decoder := json.NewDecoder(strings.NewReader(data))
		decoder.DisallowUnknownFields()

		if decoder.Decode(&result) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF ||
			result.Data.Token == "" || !result.Data.ExpiresAt.After(time.Now()) ||
			result.Data.User.ID <= 0 || result.Data.User.Email != address || result.Data.User.VerifiedAt.IsZero() {
			t.Fatal("session exchange omitted the active bearer or verified user")
		}

		return result.Data
	}

	firstSession := exchangeToken(body)
	newUser := firstSession.User
	catalanName := regexp.MustCompile(`^(valent|eixerit|content|tranquil)[a-zA-Z]+[a-zA-Z0-9]{6}$`)
	if !catalanName.MatchString(newUser.Username) || len(newUser.Username) > 32 ||
		newUser.DisplayName != newUser.Username || newUser.Bio == nil || *newUser.Bio != "" {
		t.Fatal("incorrect Catalan username, initial display name or bio")
	}

	var stored string
	if err := json.Unmarshal(newUser.ProfilePictureURL, &stored); err != nil || stored != picture {
		t.Fatal("session exchange omitted the stored profile picture")
	}

	post(exchange, body, verifyKey, 400)

	for _, route := range []struct{ path, method string }{{me, "GET"}, {logout, "POST"}} {
		header := preflight(route.path, route.method, "Authorization, X-API-Key", 204)
		allowed := strings.ToLower(header.Get("Access-Control-Allow-Headers"))

		if header.Get("Access-Control-Allow-Origin") != origin || header.Get("Access-Control-Allow-Methods") != route.method ||
			!strings.Contains(allowed, "authorization") || !strings.Contains(allowed, "x-api-key") {
			t.Fatalf("%s preflight omitted required permissions", route.path)
		}
	}
	preflight("/v1/auth/verify", "GET", "Authorization", 403)
	preflight("/v1/auth/verify", "GET", keyHeader, 403)

	bearer := "Bearer " + firstSession.Token
	request("GET", me, "", http.Header{"Authorization": {bearer}}, 401)
	request("GET", me, "", http.Header{keyHeader: {registerKey}, "Authorization": {bearer}}, 403)
	request("GET", me, "", http.Header{keyHeader: {verifyKey}, "Authorization": {"Bearer " + u.Query().Get("token")}}, 401)
	header, _ = request("GET", me, "", http.Header{keyHeader: {verifyKey}}, 401)
	scheme, _, _ := strings.Cut(header.Get("WWW-Authenticate"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		t.Fatal("missing session challenge")
	}

	getPicture := func(bearer string, want user) json.RawMessage {
		t.Helper()

		header, profile := request("GET", me, "", http.Header{keyHeader: {verifyKey}, "Authorization": {bearer}}, 200)
		var current struct {
			Data user `json:"data"`
		}

		decoder := json.NewDecoder(strings.NewReader(profile))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&current); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF ||
			header.Get("Cache-Control") != "no-store" || current.Data.ID != want.ID ||
			current.Data.Email != address || !current.Data.VerifiedAt.Equal(want.VerifiedAt) ||
			current.Data.Username != want.Username || current.Data.DisplayName != want.DisplayName ||
			current.Data.Bio == nil || *current.Data.Bio != *want.Bio {
			t.Fatal("current-user response did not match the verified user")
		}

		return current.Data.ProfilePictureURL
	}

	if err := json.Unmarshal(getPicture(bearer, newUser), &stored); err != nil || stored != picture {
		t.Fatal("current-user response omitted the stored profile picture")
	}

	if tag, err := pool.Exec(ctx, setPicture, nil, address); err != nil || tag.RowsAffected() != 1 {
		t.Fatal("cannot clear the verified user's profile picture")
	}

	if getPicture(bearer, newUser) != nil {
		t.Fatal("current-user response included a cleared profile picture")
	}

	headers := http.Header{"Origin": {origin}, "Authorization": {bearer}}
	request("POST", logout, "", headers, 401)
	headers.Set(keyHeader, verifyKey)
	request("POST", logout, "", headers, 403)
	post(logout, "", registerKey, 401)

	headers.Set(keyHeader, registerKey)
	request("POST", logout+"?unexpected=1", "", headers, 400)
	request("POST", logout, "{}", headers, 400)

	header, reply := request("POST", logout, "", headers, 204)
	if reply != "" || header.Get("Cache-Control") != "no-store" {
		t.Fatal("expected an empty, uncached logout response")
	}

	request("POST", logout, "", headers, 401)
	headers.Set(keyHeader, verifyKey)
	request("GET", me, "", headers, 401)

	const customize = "UPDATE users SET username = 'CustomCat', display_name = 'Custom Cat', bio = 'Hello!' WHERE id = $1"
	if tag, err := pool.Exec(ctx, customize, newUser.ID); err != nil || tag.RowsAffected() != 1 {
		t.Fatal("cannot customize verified user")
	}

	defaultLocale := strings.Replace(payload, `,"locale":"ca"`, "", 1)
	_, existing := post(register, defaultLocale, registerKey, 202)
	repeatPath := verifyPath("pt")
	if existing != first || repeatPath == path {
		t.Fatal("existing user did not receive an equivalent response and a fresh verification link")
	}

	header, _ = request("GET", repeatPath, "", nil, 303)
	location, err := url.Parse(header.Get("Location"))
	if err != nil || location.Query().Get("token") == "" {
		t.Fatal("missing exchange token for returning user")
	}

	secondSession := exchangeToken(`{"token":"` + location.Query().Get("token") + `"}`)
	returning := secondSession.User
	if returning.ID != newUser.ID || !returning.VerifiedAt.Equal(newUser.VerifiedAt) || returning.Username != "CustomCat" ||
		returning.DisplayName != "Custom Cat" || returning.Bio == nil || *returning.Bio != "Hello!" {
		t.Fatal("repeat sign-in changed the user identity or customized profile")
	}

	if getPicture("Bearer "+secondSession.Token, returning) != nil {
		t.Fatal("returning user unexpectedly has a profile picture")
	}
}
