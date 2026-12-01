package handler

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

// requireManageableUser checks that the authenticated administrator may
// manage the target user (see repository.CanManageUser). A user outside the
// administrator's organisation scope is reported exactly like a user that
// does not exist. It writes the response and returns false when the request
// must stop.
func (h *Handler) requireManageableUser(w http.ResponseWriter, r *http.Request, uuid pgtype.UUID) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.userScope == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "user access check is unavailable"})
		return false
	}
	allowed, err := h.userScope.CanManageUser(r.Context(), principal.UserID, uuid)
	if err != nil {
		slog.Error("check user management access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify user access"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return false
	}
	return true
}
