package redirect

import "testing"

func TestParse(t *testing.T) {
	u, err := Parse("HTTPS://Did.Cat:8443/callback?lang=ca&state=one%20two")
	if err != nil || u.String() != "https://did.cat:8443/callback?lang=ca&state=one%20two" {
		t.Fatalf("valid destination rejected: %v", err)
	}

	for _, raw := range []string{
		"//did.cat/path", "https:did.cat/path", "https:///path", "https://me@did.cat/path", "https://did.cat/#part",
		"https://did.cat/#", "http://did.cat/path", "ftp://localhost/path", "https://did.cat:0/path",
		"https://did.cat:65536/path", "https://did.cat:/path", "https://did.cat:0443/path", "https://[did.cat]/path",
		"http://localhost.evil.example/path", "http://127.1/path", "https://0177.0.0.1/path", "https://0x7f000001/path",
		"https://did..cat/path", "https://did.cat./path", "https://did.cat//x", "https://did.cat/./x",
		"https://did.cat/a/../x", "https://did.cat/a\\b", "https://did.cat/a%2fb", "https://did.cat/a%5cb",
		"https://did.cat/%2E%2e/x", "https://did.cat/a%252fb", "https://did.cat/a%3Fb", "https://did.cat/a;x",
		"https://did.cat/%ff", "https://did.cat/a\nb", "https://did.cat/has space", "https://did.cat/*",
		"https://did.cat/?token=x", "https://did.cat/?%74oken=x", "https://did.cat/?TOKEN=x",
		"https://did.cat/?token%5B%5D=x", "https://did.cat/?x=%0a", "https://did.cat/?x=1;x=2",
		"https://did.cat/?x=1&x=2", "https://did.cat/?x=%zz",
	} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("accepted invalid URL %q", raw)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		raw     string
		want    bool
	}{
		{"https://did.cat/*", "https://did.cat", true},
		{"https://did.cat/*", "https://did.cat/profile", true},
		{"https://did.cat/*", "https://did.cat/users/accept", false},
		{"https://DID.cat/registration/*/accept", "https://did.cat/registration/123/accept?lang=pt", true},
		{"https://did.cat/registration/*/accept", "https://did.cat/registration/a/b/accept", false},
		{"https://did.cat/reg*/**", "https://did.cat/registration/a/b/accept", true},
		{"https://did.cat/reg*/**", "https://did.cat/registration", false},
		{"https://did.cat/**", "https://did.cat.evil.example/", false},
		{"https://did.cat/**", "https://did.cat:443/", false},
		{"https://did.cat/**", "https://did.cat:8443/", false},
		{"https://app.did.cat/**", "https://app.did.cat/callback", true},
		{"https://a.b.did.cat:444/**", "https://a.b.did.cat:444/callback", true},
		{"https://*.did.cat/**", "https://app.did.cat/callback", false},
		{"https://did.cat/**", "https://app.did.cat/callback", false},
		{"https://evildid.cat/**", "https://evildid.cat/callback", false},
		{"https://did.cat.example/**", "https://did.cat.example/callback", false},
		{"https://other.example/**", "https://other.example/callback", false},
		{"http://localhost:8080/**", "http://localhost:8080/callback", false},
		{"https://localhost/**", "http://localhost/callback", false},
		{"http://[::1]:3000/*", "http://[::1]:3000/callback", false},
		{"http://127.0.0.1:3000/*", "http://127.0.0.1:3000/callback", false},
		{"https://*.cat/*", "https://did.cat/callback", false},
		{"https://did.cat/**/accept", "https://did.cat/abc/accept", false},
		{"https://did.cat/a%2A", "https://did.cat/abc", false},
		{"https://did.cat/*?lang=en", "https://did.cat/callback?lang=en", false},
	} {
		dest, err := Parse(tc.raw)
		if err != nil {
			t.Fatalf("parse %q: %v", tc.raw, err)
		}

		if got := Match(tc.pattern, dest); got != tc.want {
			t.Errorf("match(%q, %q) = %t, want %t", tc.pattern, tc.raw, got, tc.want)
		}
	}
}
