package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
)

type EncounterAccessChecker interface {
	CanAccessEncounter(context.Context, int64, int64) (bool, error)
}

// RequireEncounterAccess protects /encounters/{id}/... routes before any
// lookup or mutation. An encounter outside the caller's scope is reported as
// not found, so other organisations' encounters are not revealed.
func RequireEncounterAccess(checker EncounterAccessChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := PrincipalFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "authentication is required")
				return
			}
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil || id <= 0 {
				writeAuthError(w, http.StatusBadRequest, "encounter id must be a positive integer")
				return
			}
			allowed, err := checker.CanAccessEncounter(r.Context(), principal.UserID, id)
			if err != nil {
				slog.Error("check encounter access", "error", err)
				writeAuthError(w, http.StatusInternalServerError, "could not verify encounter access")
				return
			}
			if !allowed {
				writeAuthError(w, http.StatusNotFound, "encounter not found")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
