package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestBrowserOrigins(t *testing.T) {
	const app = "https://app.did.cat"

	handler := New(nil)
	for _, tc := range []struct {
		origins []string
		allow   bool
	}{
		{nil, true},
		{[]string{app}, true},
		{[]string{"https://admin.eu.DID.CAT:443"}, true},
		{[]string{"https://did.cat"}, false},
		{[]string{"https://notdid.cat"}, false},
		{[]string{"https://app.did.cat.example"}, false},
		{[]string{"http://app.did.cat"}, false},
		{[]string{app + ":8443"}, false},
		{[]string{app + "/"}, false},
		{[]string{"https://outside.example@app.did.cat"}, false},
		{[]string{"https://outside.example/?next=.did.cat"}, false},
		{[]string{"https://-app.did.cat"}, false},
		{[]string{"https://" + strings.Repeat("a", 64) + ".did.cat"}, false},
		{[]string{"null"}, false},
		{[]string{""}, false},
		{[]string{app, app}, false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
		for _, origin := range tc.origins {
			r.Header.Add("Origin", origin)
		}

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)

		status, origin := http.StatusForbidden, ""
		if tc.allow {
			status = http.StatusOK
			origin = r.Header.Get("Origin")
		}

		if w.Code != status || w.Header().Get("Access-Control-Allow-Origin") != origin {
			t.Errorf("origins %q: got %d, headers %v", tc.origins, w.Code, w.Header())
		}

		if !slices.Contains(w.Header().Values("Vary"), "Origin") || w.Header().Get("Access-Control-Allow-Credentials") != "" {
			t.Errorf("origins %q: unexpected cache or credentials policy", tc.origins)
		}
	}
}

func TestProbePreflight(t *testing.T) {
	const app = "https://app.did.cat"

	handler := New(nil)
	for _, tc := range []struct {
		path, origin, method, headers string
		status                        int
	}{
		{"/v1/ready", app, "GET", "content-type", 204},
		{"/v1/ready", app, "HEAD", "", 204},
		{"/v1/ready", app, "POST", "", 403},
		{"/v1/ready", app, "GET", "content-type, x-extra", 403},
		{"/v1/ready", "https://outside.example", "GET", "", 403},
		{"/v1/ready", "", "GET", "", 400},
		{"/v1/ready", app, "", "content-type", 400},
		{"/missing", app, "GET", "", 404},
		{"/v1/ready", "", "", "", 204},
	} {
		r := httptest.NewRequest(http.MethodOptions, tc.path, nil)
		for key, value := range map[string]string{
			"Origin":                         tc.origin,
			"Access-Control-Request-Method":  tc.method,
			"Access-Control-Request-Headers": tc.headers,
		} {
			if value != "" {
				r.Header.Set(key, value)
			}
		}

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)

		h := w.Header()
		if w.Code != tc.status || !slices.Contains(h.Values("Vary"), "Access-Control-Request-Method") ||
			!slices.Contains(h.Values("Vary"), "Access-Control-Request-Headers") {
			t.Fatalf("preflight %+v: got %d, headers %v", tc, w.Code, h)
		}

		methods, headers := "", ""
		if tc.status == 204 && tc.origin != "" {
			methods = "GET, HEAD"
			if tc.headers != "" {
				headers = "Content-Type"
			}
		}

		if h.Get("Access-Control-Allow-Methods") != methods || h.Get("Access-Control-Allow-Headers") != headers {
			t.Fatalf("preflight %+v: unexpected permissions %v", tc, h)
		}
	}
}
