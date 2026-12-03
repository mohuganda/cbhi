package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("encode response", "error", err)
	}
}

// writeFieldError writes {"error": message, "fields": {field: message}} so
// forms can show the message under the matching input. The "error" key keeps
// the existing response shape for clients that only read it.
func writeFieldError(w http.ResponseWriter, status int, field, message string) {
	writeJSON(w, status, map[string]any{"error": message, "fields": map[string]string{field: message}})
}

// writeValidationError writes a 400 response, adding "fields" when err names
// the failing request field.
func writeValidationError(w http.ResponseWriter, err error) {
	var fieldErr *service.FieldError
	if errors.As(err, &fieldErr) {
		writeFieldError(w, http.StatusBadRequest, fieldErr.Field, err.Error())
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

// writeBodyError writes 413 for a body over the size limit, otherwise 400 with message.
func writeBodyError(w http.ResponseWriter, err error, message string) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body is too large"})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
}

// actor is the authenticated username for audit columns; request values are ignored.
func actor(w http.ResponseWriter, r *http.Request) (string, bool) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok || strings.TrimSpace(principal.Username) == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return "", false
	}
	return principal.Username, true
}
