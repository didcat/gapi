package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestAuthCORS(t *testing.T) {
	const approved = "https://did.cat"
	const unavailable = "https://app.did.cat:8080"

	send := routeClient(t, func(app *fiber.App) {
		methods := map[string][]string{http.MethodPost: {fiber.HeaderContentType, keyHeader}}
		access, preflight := authCORS(methods, func(ctx context.Context, origin string) (bool, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("unbounded origin lookup")
			}

			if origin == unavailable {
				return false, errors.New("private database details")
			}

			return origin == approved, nil
		})

		app.Post("/auth", access, func(c fiber.Ctx) error {
			return c.SendStatus(http.StatusAccepted)
		})
		app.Options("/auth", access, preflight)
	})

	for _, tc := range []struct {
		origins []string
		status  int
	}{
		{nil, 202},
		{[]string{"https://app.did.cat"}, 202},
		{[]string{approved}, 202},
		{[]string{approved, approved}, 403},
		{[]string{unavailable}, 503},
		{[]string{"https://did.cat:8443"}, 403},
		{[]string{"https://outside.example"}, 403},
		{[]string{approved + "/"}, 403},
	} {
		req := httptest.NewRequest(http.MethodPost, "/auth", nil)
		req.Header["Origin"] = tc.origins

		res, body := send(req)
		origin := ""

		if tc.status == 202 && len(tc.origins) == 1 {
			origin = tc.origins[0]
		}

		if res.StatusCode != tc.status || res.Header.Get("Access-Control-Allow-Origin") != origin || strings.Contains(body, "private") {
			t.Errorf("origins %q: got %d, headers %v", tc.origins, res.StatusCode, res.Header)
		}

		if !varies(res.Header, "Origin") || res.Header.Get("Access-Control-Allow-Credentials") != "" {
			t.Errorf("origins %q: invalid cache or credentials policy", tc.origins)
		}
	}

	for _, tc := range []struct {
		method, headers string
		status          int
	}{
		{"POST", "Content-Type", 204},
		{"POST", "", 204},
		{"POST", "Content-Type, X-API-Key", 204},
		{"POST", "Authorization", 403},
		{"GET", "Content-Type", 403},
		{"", "Content-Type", 400},
	} {
		req := httptest.NewRequest(http.MethodOptions, "/auth", nil)
		req.Header.Set("Origin", approved)

		if tc.method != "" {
			req.Header.Set("Access-Control-Request-Method", tc.method)
		}

		if tc.headers != "" {
			req.Header.Set("Access-Control-Request-Headers", tc.headers)
		}

		res, _ := send(req)
		h := res.Header

		if res.StatusCode != tc.status || !varies(h, "Access-Control-Request-Headers") || !varies(h, "Access-Control-Request-Method") {
			t.Errorf("preflight %+v: got %d, headers %v", tc, res.StatusCode, h)
		}

		wantHeaders := ""
		if tc.headers != "" {
			wantHeaders = "Content-Type, X-API-Key"
		}

		if tc.status == 204 && (h.Get("Access-Control-Allow-Methods") != "POST" ||
			h.Get("Access-Control-Allow-Headers") != wantHeaders || h.Get("Access-Control-Allow-Origin") != approved ||
			h.Get("Access-Control-Allow-Credentials") != "") {
			t.Errorf("preflight %+v: invalid permissions %v", tc, h)
		}
	}
}
