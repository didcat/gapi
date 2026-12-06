package redirect

import (
	"net/url"
	"strings"
)

func ValidOrigin(origin string) bool {
	_, ok := parseOrigin(origin)

	return ok
}

func MatchOrigin(pattern, origin string) bool {
	actual, ok := parseOrigin(origin)
	if !ok {
		return false
	}

	rule, err := parse(pattern, true)
	if err != nil {
		return false
	}

	return actual.Scheme == rule.Scheme && strings.TrimSuffix(actual.Host, ":443") == strings.TrimSuffix(rule.Host, ":443")
}

func parseOrigin(origin string) (*url.URL, bool) {
	_, host, ok := strings.Cut(origin, "://")
	if !ok || strings.ContainsAny(host, "/?#") {
		return nil, false
	}

	u, err := parse(origin, true)

	return u, err == nil
}
