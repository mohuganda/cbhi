package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// requireAccessiblePolicyMember checks that the authenticated user may change
// the existing enrolment: its member must be inside the user's organisation
// scope and its current package must belong to the user's organisations.
// Checking only the requested package would let a user move another
// organisation's enrolment, and with it the member, into their own package.
// Anything out of scope is reported exactly like a missing enrolment.
func (h *Handler) requireAccessiblePolicyMember(w http.ResponseWriter, r *http.Request, id int64) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.policyMemberLocator == nil || h.memberAccess == nil || h.policies == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "enrollment access check is unavailable"})
		return false
	}
	notFound := func() bool {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": repository.ErrPolicyMemberNotFound.Error()})
		return false
	}
	failed := func(err error) bool {
		slog.Error("check policy member access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify enrollment access"})
		return false
	}
	memberID, policyID, err := h.policyMemberLocator.Locate(r.Context(), id)
	if errors.Is(err, repository.ErrPolicyMemberNotFound) {
		return notFound()
	}
	if err != nil {
		return failed(err)
	}
	allowed, err := h.memberAccess.CanAccessMember(r.Context(), principal.UserID, memberID, "")
	if err != nil {
		return failed(err)
	}
	if !allowed {
		return notFound()
	}
	allowed, err = h.policies.CanEnrollPolicy(r.Context(), principal.UserID, policyID)
	if err != nil {
		return failed(err)
	}
	if !allowed {
		return notFound()
	}
	return true
}
