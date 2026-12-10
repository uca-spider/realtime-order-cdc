package http

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// ErrorResponse is the single error shape every endpoint returns:
//
//	{"error": {"code": "insufficient_stock", "message": "..."}}
//
// Keeping one shape means clients can parse errors the same way everywhere.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody carries a stable machine-readable code and a human-readable message.
// Clients branch on Code; Message is for humans and may change.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeJSON writes v as JSON with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The status line and headers are already on the wire, so we cannot
		// change the response any more — all we can do is record it.
		slog.Error("encode response body", "err", err)
	}
}

// writeError writes an error using the standard error shape.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, ErrorResponse{Error: ErrorBody{Code: code, Message: message}})
}
