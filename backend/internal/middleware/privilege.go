package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
)

// PrivilegeLoader returns the privilege codes a user currently holds.
type PrivilegeLoader interface {
	ListActivePrivilegeCodes(context.Context, int64) ([]string, error)
}

// RequirePrivilege allows a request when the authenticated user currently
// holds at least one of codes. Privileges are loaded from the database on
// every request rather than read from the token, so a revoked role or
// privilege grant stops working immediately. It must run after Authenticate.
func RequirePrivilege(loader PrivilegeLoader, codes ...string) func(http.Handler) http.Handler {
	required := make([]string, 0, len(codes))
	for _, code := range codes {
		if code = strings.ToUpper(strings.TrimSpace(code)); code != "" {
			required = append(required, code)
		}
	}
	if len(required) == 0 {
		// A route with no privileges listed would silently allow everyone.
		panic("middleware.RequirePrivilege: at least one privilege code is required")
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := PrincipalFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "authentication is required")
				return
			}
			if loader == nil {
				writeAuthError(w, http.StatusServiceUnavailable, "privilege check is unavailable")
				return
			}
			held, err := loader.ListActivePrivilegeCodes(r.Context(), principal.UserID)
			if err != nil {
				slog.Error("load user privileges", "error", err)
				writeAuthError(w, http.StatusInternalServerError, "could not verify permissions")
				return
			}
			for _, code := range held {
				code = strings.ToUpper(strings.TrimSpace(code))
				for _, want := range required {
					if code == want {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			writeAuthError(w, http.StatusForbidden, "you do not have permission to access this resource")
		})
	}
}
