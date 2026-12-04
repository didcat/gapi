package api

import (
	"context"
	"net/http"
	"time"
)

const readyTimeout = 2 * time.Second

func New(ping func(context.Context) error) http.Handler {
	mux := http.NewServeMux()

	handleProbe(mux, "/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeStatus(w, "ok")
	})

	handleProbe(mux, "/v1/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()

		if err := ping(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "not_ready", "Service is unavailable.")
			return
		}

		writeStatus(w, "ready")
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "Route not found.")
	})

	return cors(mux)
}

func handleProbe(mux *http.ServeMux, path string, handler http.HandlerFunc) {
	mux.HandleFunc("GET "+path, validateProbe(handler))
	mux.HandleFunc("OPTIONS "+path, validateProbe(probeOptions))

	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", probeMethods)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	})
}

func validateProbe(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
			writeError(w, http.StatusBadRequest, "invalid_request", "Probes accept no query parameters or body.")
			return
		}

		handler(w, r)
	}
}
