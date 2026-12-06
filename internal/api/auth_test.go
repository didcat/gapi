package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestAuthRateLimits(t *testing.T) {
	send := routeClient(t, Routes(nil, nil, &Auth{}))
	const origin = "https://app.did.cat"

	for _, route := range []struct {
		method, path string
		limit        int
	}{
		{"POST", "/v1/auth/register", 10},
		{"GET", "/v1/auth/verify", 30},
		{"POST", "/v1/auth/exchange", 30},
	} {
		for i := range route.limit + 1 {
			r := httptest.NewRequest(route.method, route.path, nil)
			r.Header.Set("Origin", origin)
			r.Header.Set("X-Forwarded-For", "192.0.2."+strconv.Itoa(i+1))
			res, body := send(r)

			if i < route.limit {
				if res.StatusCode != http.StatusBadRequest {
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
	send := routeClient(t, Routes(nil, nil, &Auth{locale: "en"}))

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

		if res, _ := send(req); res.StatusCode != tc.status {
			t.Fatalf("registration status %d, want %d", res.StatusCode, tc.status)
		}
	}
}
