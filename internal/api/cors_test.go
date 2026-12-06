package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func varies(h http.Header, name string) bool {
	for value := range strings.SplitSeq(strings.Join(h.Values("Vary"), ","), ",") {
		if strings.EqualFold(strings.TrimSpace(value), name) {
			return true
		}
	}

	return false
}

func TestBrowserOrigins(t *testing.T) {
	const app = "https://app.did.cat"

	send := probeClient(t, nil)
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

		res, _ := send(r)

		status, origin := http.StatusForbidden, ""
		if tc.allow {
			status = http.StatusOK
			origin = r.Header.Get("Origin")
		}

		if res.StatusCode != status || res.Header.Get("Access-Control-Allow-Origin") != origin {
			t.Errorf("origins %q: got %d, headers %v", tc.origins, res.StatusCode, res.Header)
		}

		if !varies(res.Header, "Origin") || res.Header.Get("Access-Control-Allow-Credentials") != "" {
			t.Errorf("origins %q: unexpected cache or credentials policy", tc.origins)
		}
	}
}

func TestProbePreflight(t *testing.T) {
	const app = "https://app.did.cat"

	send := probeClient(t, nil)
	for _, tc := range []struct {
		path, origin, method, headers string
		status                        int
	}{
		{"/v1/ready", app, "GET", "content-type", 204},
		{"/v1/ready", app, "GET", "x-api-key", 204},
		{"/v1/health", app, "HEAD", "X-Api-Key, content-type", 204},
		{"/v1/ready", app, "HEAD", "", 204},
		{"/v1/ready", app, "POST", "", 403},
		{"/v1/ready", app, "GET", "content-type, x-extra", 403},
		{"/v1/ready", "https://outside.example", "GET", "", 403},
		{"/v1/ready", "", "GET", "", 400},
		{"/v1/ready", app, "", "content-type", 400},
		{"/missing", app, "GET", "", 404},
		{"/v1/ready?arg=1", app, "GET", "", 400},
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

		res, _ := send(r)

		h := res.Header
		if res.StatusCode != tc.status || !varies(h, "Access-Control-Request-Method") ||
			!varies(h, "Access-Control-Request-Headers") {
			t.Fatalf("preflight %+v: got %d, headers %v", tc, res.StatusCode, h)
		}

		methods, headers := "", ""
		if tc.status == 204 && tc.origin != "" {
			methods = "GET, HEAD"
			if tc.headers != "" {
				headers = "Content-Type, X-API-Key"
			}
		}

		if h.Get("Access-Control-Allow-Methods") != methods || h.Get("Access-Control-Allow-Headers") != headers {
			t.Fatalf("preflight %+v: unexpected permissions %v", tc, h)
		}

		if tc.status == 204 && h.Get("Allow") != "GET, HEAD, OPTIONS" {
			t.Fatalf("preflight %+v: unexpected Allow header %q", tc, h.Get("Allow"))
		}

		if tc.status == 204 && (h.Get("Access-Control-Allow-Origin") != tc.origin || h.Get("Access-Control-Allow-Credentials") != "") {
			t.Fatalf("preflight %+v: unexpected origin or credentials policy %v", tc, h)
		}
	}
}

func TestRepeatedPreflightHeaders(t *testing.T) {
	send := probeClient(t, nil)

	for _, tc := range []struct {
		methods, headers []string
		status           int
	}{
		{[]string{"GET", "HEAD"}, nil, 400},
		{[]string{"GET"}, []string{"content-type", "x-extra"}, 403},
		{[]string{"GET"}, []string{"content-type", "Content-Type"}, 204},
	} {
		r := httptest.NewRequest(http.MethodOptions, "/v1/health", nil)
		r.Header.Set("Origin", "https://app.did.cat")
		r.Header["Access-Control-Request-Method"] = tc.methods
		r.Header["Access-Control-Request-Headers"] = tc.headers

		res, _ := send(r)
		if res.StatusCode != tc.status {
			t.Errorf("methods %q, headers %q: got %d", tc.methods, tc.headers, res.StatusCode)
		}
	}
}
