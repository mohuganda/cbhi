package handler

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

// requireAccessibleGroup checks that the authenticated user may use the group
// with groupNumber: it must be owned by a unit in the user's organisation
// hierarchy. A group outside that scope is reported exactly like a group that
// does not exist. An empty number is left for normal validation to reject. It
// writes the response and returns false when the request must stop.
func (h *Handler) requireAccessibleGroup(w http.ResponseWriter, r *http.Request, groupNumber string) bool {
	groupNumber = strings.TrimSpace(groupNumber)
	if groupNumber == "" {
		return true
	}
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.groupAccess == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "group access check is unavailable"})
		return false
	}
	allowed, err := h.groupAccess.CanAccessGroup(r.Context(), principal.UserID, groupNumber)
	if err != nil {
		slog.Error("check group access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify group access"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "group not found"})
		return false
	}
	return true
}
