package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"did.cat/gapi/internal/apikey"
)

func TestAuthRateLimits(t *testing.T) {
	send := routeClient(t, Routes(nil, nil, &Auth{}))
	const origin = "https://app.did.cat"

	for _, route := range []struct {
		method, path  string
		limit, status int
	}{
		{"POST", "/v1/auth/register", 10, http.StatusUnauthorized},
		{"GET", "/v1/auth/verify", 30, http.StatusBadRequest},
		{"POST", "/v1/auth/exchange", 30, http.StatusUnauthorized},
		{"GET", "/v1/auth/me", 30, http.StatusUnauthorized},
		{"PATCH", "/v1/auth/me", 30, http.StatusUnauthorized},
		{"POST", "/v1/auth/logout", 30, http.StatusUnauthorized},
	} {
		for i := range route.limit + 1 {
			r := httptest.NewRequest(route.method, route.path, nil)
			r.Header.Set("Origin", origin)
			r.Header.Set("X-Forwarded-For", "192.0.2."+strconv.Itoa(i+1))
			res, body := send(r)

			if i < route.limit {
				if res.StatusCode != route.status {
					t.Fatalf("%s attempt %d: got %d", route.path, i+1, res.StatusCode)
				}

				continue
			}

			if res.StatusCode != http.StatusTooManyRequests || !strings.Contains(body, `"code":"rate_limited"`) ||
				res.Header.Get("Retry-After") == "" || res.Header.Get("Access-Control-Allow-Origin") != origin ||
				res.Header.Get("Access-Control-Expose-Headers") != "Retry-After" {
				t.Fatalf("%s: missing browser-readable rate limit response", route.path)
			}
		}
	}
}

func TestRegistrationRejectsInvalidInputs(t *testing.T) {
	verify := func(_ context.Context, key, scope string) error {
		if key != testKey || scope != apikey.AuthRegister {
			return apikey.ErrScope
		}

		return nil
	}

	send := routeClient(t, Routes(nil, verify, &Auth{locale: "en"}))

	for _, tc := range []struct {
		email, destination, locale string
		status                     int
	}{
		{"invalid", "https://did.cat/", "en", 400},
		{"a@example.org", "", "ca", 400},
		{"a@example.org", "https://did.cat/", "fr", 400},
		{"a@example.org", "https://did.cat/", "", 503},
	} {
		body := `{"email":"` + tc.email + `","redirect_url":"` + tc.destination + `","locale":"` + tc.locale + `"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(keyHeader, testKey)

		if res, _ := send(req); res.StatusCode != tc.status {
			t.Fatalf("registration status %d, want %d", res.StatusCode, tc.status)
		}
	}
}

func TestMeRequest(t *testing.T) {
	verify := func(_ context.Context, key, scope string) error {
		if key != testKey || scope != apikey.AuthVerify {
			return apikey.ErrScope
		}

		return nil
	}

	send := routeClient(t, Routes(nil, verify, &Auth{}))
	bearer := "Bearer " + strings.Repeat("A", 43)

	for _, tc := range []struct {
		query, body string
		headers     []string
		status      int
	}{
		{"", "", []string{"Basic abc"}, 401},
		{"", "", []string{"Bearer"}, 401},
		{"", "", []string{bearer, bearer}, 401},
		{"?user_id=42", "", []string{bearer}, 400},
		{"", "{}", []string{bearer}, 400},
	} {
		req := httptest.NewRequest(http.MethodGet, "/v1/auth/me"+tc.query, strings.NewReader(tc.body))
		req.Header.Set(keyHeader, testKey)
		req.Header["Authorization"] = tc.headers

		res, _ := send(req)
		if res.StatusCode != tc.status || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("expected uncacheable %d response, got %d", tc.status, res.StatusCode)
		}
	}
}
