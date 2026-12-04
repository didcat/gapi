package api

import (
	"encoding/json"
	"net/http"
)

type response struct {
	Data  *probeStatus `json:"data,omitempty"`
	Error *problem     `json:"error,omitempty"`
}

type probeStatus struct {
	Status string `json:"status"`
}

type problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeStatus(w http.ResponseWriter, state string) {
	writeJSON(w, http.StatusOK, response{Data: &probeStatus{Status: state}})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, response{Error: &problem{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, body response) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		panic(http.ErrAbortHandler)
	}
}
