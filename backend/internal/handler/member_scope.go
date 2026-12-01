package handler

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

// requireAccessibleMember checks that the authenticated user may act on the
// member identified by memberID (when positive) or memberNumber, using the
// same organisation scope as member routes (middleware.RequireMemberAccess).
//
// A member outside the caller's scope is reported exactly like a member that
// does not exist, so the response does not reveal records in other
// organisations. Requests that identify no member are left for normal
// validation to reject. It writes the response and returns false when the
// request must stop.
func (h *Handler) requireAccessibleMember(w http.ResponseWriter, r *http.Request, memberID int64, memberNumber string) bool {
	memberNumber = strings.TrimSpace(memberNumber)
	if memberID <= 0 {
		memberID = 0
		if memberNumber == "" {
			return true
		}
	}
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.memberAccess == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "member access check is unavailable"})
		return false
	}
	allowed, err := h.memberAccess.CanAccessMember(r.Context(), principal.UserID, memberID, memberNumber)
	if err != nil {
		slog.Error("check member access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify member access"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member not found"})
		return false
	}
	return true
}
