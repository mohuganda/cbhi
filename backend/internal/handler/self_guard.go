package handler

import (
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

// isSelf reports whether the target user is the authenticated user.
func isSelf(r *http.Request, target pgtype.UUID) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		return false
	}
	var own pgtype.UUID
	if err := own.Scan(principal.UserUUID); err != nil || !own.Valid {
		return false
	}
	return own.Bytes == target.Bytes
}

// rejectSelf writes 403 and returns true when the target user is the
// authenticated user. Administrators cannot change their own roles, or
// deactivate or delete their own account: another administrator must.
func rejectSelf(w http.ResponseWriter, r *http.Request, target pgtype.UUID, message string) bool {
	if !isSelf(r, target) {
		return false
	}
	writeJSON(w, http.StatusForbidden, map[string]string{"error": message})
	return true
}

// deactivates reports whether an update would leave the account inactive. An
// empty status is left to validation, which rejects it.
func deactivates(status string, isActive bool) bool {
	status = strings.TrimSpace(status)
	return !isActive || (status != "" && !strings.EqualFold(status, "active"))
}
