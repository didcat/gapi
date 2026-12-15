package redirect

import (
	"errors"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	errURL   = errors.New("invalid redirect URL")
	label    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	numeric  = regexp.MustCompile(`^([0-9]+|0x[0-9a-f]*)$`)
	segment  = regexp.MustCompile(`^[a-zA-Z0-9._~*-]*$`)
	queryKey = regexp.MustCompile(`^[a-zA-Z0-9._~-]+$`)
)

func Parse(raw string) (*url.URL, error) {
	return parse(raw, false)
}

func Match(pattern string, target *url.URL) bool {
	if target == nil {
		return false
	}

	rule, err := parse(pattern, true)
	if err != nil || rule.Scheme != target.Scheme || rule.Host != target.Host {
		return false
	}

	parts := strings.Split(rule.Path, "/")
	actual := strings.Split(target.Path, "/")
	for i, part := range parts {
		if i >= len(actual) {
			return false
		}

		if part == "**" {
			return true
		}

		ok, _ := path.Match(part, actual[i])
		if !ok {
			return false
		}
	}

	return len(parts) == len(actual)
}

func parse(raw string, pattern bool) (*url.URL, error) {
	if raw == "" || len(raw) > 4096 || strings.ContainsAny(raw, "#\\") {
		return nil, errURL
	}

	for i := range len(raw) {
		if raw[i] <= ' ' || raw[i] > '~' {
			return nil, errURL
		}
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Opaque != "" {
		return nil, errURL
	}

	u.Host = strings.ToLower(u.Host)
	host := u.Hostname()
	if !validHost(u) || !validScheme(u.Scheme, host) {
		return nil, errURL
	}

	if pattern && (u.Scheme != "https" || (host != "did.cat" && !strings.HasSuffix(host, ".did.cat"))) {
		return nil, errURL
	}

	if u.Path == "" {
		u.Path = "/"
	}

	base, _, _ := strings.Cut(raw, "?")
	if strings.Contains(base, "%") || strings.Contains(u.Path, "//") {
		return nil, errURL
	}

	parts := strings.Split(u.Path, "/")
	for i, part := range parts {
		if strings.Contains(part, "**") && (part != "**" || i != len(parts)-1) {
			return nil, errURL
		}

		if part == "." || part == ".." || !segment.MatchString(part) || (!pattern && strings.Contains(part, "*")) {
			return nil, errURL
		}
	}

	if (pattern && (u.RawQuery != "" || u.ForceQuery)) || !validQuery(u.RawQuery) {
		return nil, errURL
	}

	return u, nil
}

func validScheme(scheme, host string) bool {
	if scheme == "https" {
		return true
	}

	ip, err := netip.ParseAddr(host)

	return scheme == "http" && (host == "localhost" || (err == nil && ip.IsLoopback()))
}

func validHost(u *url.URL) bool {
	host, port := u.Hostname(), u.Port()
	authority := host

	ip, err := netip.ParseAddr(host)
	if err == nil {
		if ip.Zone() != "" {
			return false
		}

		if ip.Is6() {
			authority = "[" + host + "]"
		}
	} else {
		labels := strings.Split(host, ".")
		if len(host) > 253 || numeric.MatchString(labels[len(labels)-1]) {
			return false
		}

		for _, part := range labels {
			if !label.MatchString(part) {
				return false
			}
		}
	}

	if port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != port {
			return false
		}

		authority += ":" + port
	}

	return u.Host == authority
}

func validQuery(raw string) bool {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return false
	}

	for key, vals := range values {
		if !queryKey.MatchString(key) || strings.EqualFold(key, "token") || len(vals) != 1 {
			return false
		}

		for _, r := range vals[0] {
			if r < ' ' || r == 127 {
				return false
			}
		}
	}

	return true
}
