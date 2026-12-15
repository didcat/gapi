package redirect

import "testing"

func TestMatchOrigin(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		origin  string
		match   bool
	}{
		{"https://did.cat:443/terms/*/accept", "https://did.cat", true},
		{"https://did.cat/terms/*/accept", "https://did.cat:443", true},
		{"https://app.did.cat:444/callback", "https://APP.did.cat:444", true},
		{"https://did.cat/callback", "https://app.did.cat", false},
		{"https://did.cat:444/callback", "https://did.cat", false},
		{"https://did.cat/**/invalid", "https://did.cat", false},
	} {
		if got := MatchOrigin(tc.pattern, tc.origin); got != tc.match {
			t.Errorf("MatchOrigin(%q, %q) = %v, want %v", tc.pattern, tc.origin, got, tc.match)
		}
	}

	for _, origin := range []string{"https://did.cat/", "https://did.cat?x", "https://did.cat/#x", "https://did.cat#",
		"https://user@did.cat", "https://did.cat:0443", "null", "https://did.cat https://did.cat"} {
		if ValidOrigin(origin) || MatchOrigin("https://did.cat/*", origin) {
			t.Errorf("unexpectedly accepted origin %q", origin)
		}
	}
}
