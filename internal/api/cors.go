package api

import (
	"net/http"
	"regexp"
	"strings"
)

const probeReads = "GET, HEAD"
const probeMethods = probeReads + ", OPTIONS"

var didcatHost = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+(?i:did\.cat)$`)

func allowedOrigin(origin string) bool {
	host, https := strings.CutPrefix(origin, "https://")
	host = strings.TrimSuffix(host, ":443")

	return https && len(host) <= 253 && didcatHost.MatchString(host)
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Add("Vary", "Origin")

		if r.Method == http.MethodOptions {
			h.Add("Vary", "Access-Control-Request-Method")
			h.Add("Vary", "Access-Control-Request-Headers")
		}

		origins := r.Header.Values("Origin")
		if len(origins) > 0 {
			if len(origins) != 1 || !allowedOrigin(origins[0]) {
				writeError(w, http.StatusForbidden, "origin_denied", "Origin is not allowed.")
				return
			}

			h.Set("Access-Control-Allow-Origin", origins[0])
		}

		next.ServeHTTP(w, r)
	})
}

func probeOptions(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Allow", probeMethods)

	methods := r.Header.Values("Access-Control-Request-Method")
	headers := r.Header.Values("Access-Control-Request-Headers")

	if len(methods) == 0 && len(headers) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if len(methods) != 1 || r.Header.Get("Origin") == "" {
		writeError(w, http.StatusBadRequest, "invalid_preflight", "Preflight requires one method and origin.")
		return
	}

	if (methods[0] != http.MethodGet && methods[0] != http.MethodHead) || !allowedHeaders(headers) {
		writeError(w, http.StatusForbidden, "preflight_denied", "Requested method or headers are not allowed.")
		return
	}

	h.Set("Access-Control-Allow-Methods", probeReads)
	if len(headers) > 0 {
		h.Set("Access-Control-Allow-Headers", "Content-Type")
	}

	w.WriteHeader(http.StatusNoContent)
}

func allowedHeaders(headers []string) bool {
	for _, line := range headers {
		for name := range strings.SplitSeq(line, ",") {
			if !strings.EqualFold(strings.Trim(name, " \t"), "Content-Type") {
				return false
			}
		}
	}

	return true
}
