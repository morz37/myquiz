package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// decodeJSON decodes the request body into dst, rejecting malformed payloads.
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

// APIError is the standard JSON error envelope returned by the API.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// JSON writes v as a JSON response with the given status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("failed to encode json response", "err", err)
	}
}

// Error writes a JSON error envelope.
func Error(w http.ResponseWriter, status int, code, msg string) {
	JSON(w, status, APIError{Code: code, Message: msg})
}
