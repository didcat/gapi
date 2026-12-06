package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"did.cat/gapi/internal/apikey"
	"did.cat/gapi/internal/server"

	"github.com/gofiber/fiber/v3"
)

const testKey = "probe-test"

func verifyTestKey(_ context.Context, key, scope string) error {
	if key != testKey || scope != apikey.MetricsRead {
		return apikey.ErrInvalid
	}

	return nil
}

func probeClient(t *testing.T, ping func(context.Context) error) func(*http.Request) (*http.Response, string) {
	t.Helper()

	send := routeClient(t, Routes(ping, verifyTestKey, &Auth{}))

	return func(r *http.Request) (*http.Response, string) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			r.Header.Set(keyHeader, testKey)
		}

		return send(r)
	}
}

func routeClient(t *testing.T, routes func(*fiber.App)) func(*http.Request) (*http.Response, string) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(ctx, ln, time.Second, routes)
	}()

	client := http.Client{Transport: &http.Transport{}, Timeout: 3 * time.Second}
	t.Cleanup(func() {
		client.CloseIdleConnections()
		stop()

		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	return func(r *http.Request) (*http.Response, string) {
		t.Helper()

		r.URL.Scheme = "http"
		r.URL.Host = ln.Addr().String()
		r.RequestURI = ""

		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()

		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}

		return res, string(body)
	}
}

func TestProbes(t *testing.T) {
	var calls atomic.Int32
	var available atomic.Bool

	send := probeClient(t, func(ctx context.Context) error {
		calls.Add(1)

		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second {
			t.Error("readiness check needs a bounded deadline")
		}

		if !available.Load() {
			return errors.New("private database details")
		}

		return nil
	})

	for _, tc := range []struct {
		method, path string
		available    bool
		status       int
		body         string
		calls        int32
	}{
		{"GET", "/v1/health", false, 200, `{"data":{"status":"ok"}}`, 0},
		{"GET", "/v1/ready", false, 503, `{"error":{"code":"not_ready","message":"Service is unavailable."}}`, 1},
		{"GET", "/v1/ready", true, 200, `{"data":{"status":"ready"}}`, 2},
		{"HEAD", "/v1/health", false, 200, "", 2},
		{"HEAD", "/v1/ready", false, 503, "", 3},
	} {
		available.Store(tc.available)
		res, body := send(httptest.NewRequest(tc.method, tc.path, nil))

		if n := calls.Load(); res.StatusCode != tc.status || strings.TrimSpace(body) != tc.body || n != tc.calls {
			t.Fatalf("%s %s: got %d %s after %d checks", tc.method, tc.path, res.StatusCode, body, n)
		}

		if res.Header.Get("Content-Type") != "application/json" || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: unexpected headers %v", tc.path, res.Header)
		}
	}
}

func TestRouteErrors(t *testing.T) {
	send := probeClient(t, func(context.Context) error {
		t.Error("invalid request reached PostgreSQL")
		return nil
	})

	for _, tc := range []struct {
		method, path string
		body         io.Reader
		status       int
		code         string
	}{
		{"GET", "/health", nil, 404, "not_found"},
		{"GET", "/v1/missing", nil, 404, "not_found"},
		{"GET", "/V1/ready", nil, 404, "not_found"},
		{"GET", "/v1/ready/", nil, 404, "not_found"},
		{"POST", "/v1/ready", nil, 405, "method_not_allowed"},
		{"GET", "/v1/ready?probe=1", nil, 400, "invalid_request"},
		{"GET", "/v1/ready", strings.NewReader("unexpected"), 400, "invalid_request"},
		{"GET", "/v1/ready", io.LimitReader(strings.NewReader("stream"), 5), 400, "invalid_request"},
	} {
		r := httptest.NewRequest(tc.method, tc.path, tc.body)
		res, data := send(r)

		var body struct {
			Data  json.RawMessage
			Error *struct{ Code string }
		}
		if err := json.Unmarshal([]byte(data), &body); err != nil {
			t.Fatal(err)
		}

		if res.StatusCode != tc.status || body.Data != nil || body.Error == nil || body.Error.Code != tc.code {
			t.Fatalf("%s %s: got %d %s", tc.method, tc.path, res.StatusCode, data)
		}

		if res.StatusCode == http.StatusMethodNotAllowed && res.Header.Get("Allow") != "GET, HEAD, OPTIONS" {
			t.Fatal("missing allowed methods")
		}
	}

	r := httptest.NewRequest(http.MethodGet, "/v1/ready", nil)
	r.TransferEncoding = []string{"chunked"}

	res, data := send(r)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(data, `"code":"invalid_request"`) {
		t.Fatalf("empty chunked request: got %d %s", res.StatusCode, data)
	}
}

func TestReadinessUsesRequestContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	routes := Routes(func(ctx context.Context) error {
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.Error("readiness lost request cancellation")
		}

		return ctx.Err()
	}, verifyTestKey, &Auth{})

	send := routeClient(t, func(app *fiber.App) {
		app.Use(func(c fiber.Ctx) error {
			c.SetContext(ctx)

			return c.Next()
		})

		routes(app)
	})

	r := httptest.NewRequest(http.MethodGet, "/v1/ready", nil)
	r.Header.Set(keyHeader, testKey)
	res, _ := send(r)
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("got %d", res.StatusCode)
	}
}

func TestProbesAuthorizeBeforeValidation(t *testing.T) {
	send := routeClient(t, Routes(func(context.Context) error {
		t.Error("unauthorized request reached the readiness check")

		return nil
	}, verifyTestKey, &Auth{}))

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, path := range []string{"/v1/health", "/v1/ready"} {
			r := httptest.NewRequest(method, path+"?invalid=1", nil)
			res, _ := send(r)
			if res.StatusCode != http.StatusUnauthorized {
				t.Fatalf("%s %s: got %d", method, path, res.StatusCode)
			}
		}
	}
}
