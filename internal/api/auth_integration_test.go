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
	const register = "/v1/auth/register"
	const exchange = "/v1/auth/exchange"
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
		SessionTTL: time.Hour, DefaultLocale: "en", ResendKey: "test", Sender: "no-reply@example.org",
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
	routes := Routes(pool.Ping, apikey.NewVerifier(pool), NewAuth(cfg, store, send))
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

	request := func(method, path, body, key string, status int) (http.Header, string) {
		t.Helper()

		req, err := http.NewRequestWithContext(ctx, method, "http://"+ln.Addr().String()+path, strings.NewReader(body))
		if err != nil {
			t.Fatal("invalid test request")
		}

		if key != "" {
			req.Header.Set(keyHeader, key)
		}

		if method == http.MethodOptions {
			req.Header.Set("Origin", origin)
			req.Header.Set("Access-Control-Request-Method", http.MethodPost)
			req.Header.Set("Access-Control-Request-Headers", "Content-Type, X-API-Key")
		}

		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", origin)
		}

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

	links := regexp.MustCompile(`https://[^()\s]+`)
	verifyPath := func() string {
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
		if !strings.Contains(msg.HTML, link) || !strings.Contains(msg.HTML, `lang="ca"`) {
			t.Fatal("expected the same verification link in the Catalan HTML email")
		}

		return u.RequestURI()
	}

	for _, path := range []string{register, exchange} {
		header, _ := request("OPTIONS", path, "", "", 204)
		if header.Get("Access-Control-Allow-Origin") != origin || !strings.Contains(header.Get("Access-Control-Allow-Headers"), keyHeader) {
			t.Fatal("preflight did not allow the client key header")
		}
	}

	request("POST", register, payload, "", 401)
	request("POST", register, payload, verifyKey, 403)
	request("POST", register, payload, registerKey, 503)
	failed := verifyPath()
	_, denied := request("GET", failed, "", "", 400)
	if !strings.Contains(denied, `"code":"invalid_token"`) {
		t.Fatal("expected the undelivered link to be invalid")
	}

	_, first := request("POST", register, payload, registerKey, 202)
	path := verifyPath()
	request("HEAD", path, "", "", 405)
	header, _ := request("GET", path, "", "", 303)
	if header.Get("Cache-Control") != "no-store" || header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("verification response lacks cache or referrer protection")
	}
	u, err := url.Parse(header.Get("Location"))
	if err != nil || u.Scheme+"://"+u.Host+u.Path != origin+"/app/accept" || u.Query().Get("state") != "test" || u.Query().Get("token") == "" {
		t.Fatal("invalid approved callback or missing exchange token")
	}
	request("GET", path, "", "", 400)

	body := `{"token":"` + u.Query().Get("token") + `"}`
	request("POST", exchange, body, "", 401)
	request("POST", exchange, body, registerKey, 403)
	request("POST", exchange, body, revoked, 401)
	_, data := request("POST", exchange, body, verifyKey, 200)
	var result struct {
		Data struct {
			Token     string
			ExpiresAt time.Time `json:"expires_at"`
			User      registration.User
		}
	}
	if json.Unmarshal([]byte(data), &result) != nil || result.Data.Token == "" || !result.Data.ExpiresAt.After(time.Now()) ||
		result.Data.User.ID <= 0 || result.Data.User.Email != address || result.Data.User.VerifiedAt.IsZero() {
		t.Fatal("session exchange omitted the active bearer or verified user")
	}
	request("POST", exchange, body, verifyKey, 400)

	_, existing := request("POST", register, payload, registerKey, 202)
	if existing != first || verifyPath() == path {
		t.Fatal("existing user did not receive an equivalent response and a fresh verification link")
	}
}
