package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type TokenVerifier interface {
	Verify(string) (model.Principal, error)
}

type principalContextKey struct{}

func Authenticate(tokens TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				writeAuthError(w, http.StatusUnauthorized, "bearer access token is required")
				return
			}
			principal, err := tokens.Verify(parts[1])
			if err != nil {
				writeAuthError(w, http.StatusUnauthorized, "access token is invalid or expired")
				return
			}
			ctx := context.WithValue(r.Context(), principalContextKey{}, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireRoles(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[strings.ToLower(strings.TrimSpace(role))] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := PrincipalFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "authentication is required")
				return
			}
			for _, role := range principal.Roles {
				if _, ok := allowed[strings.ToLower(strings.TrimSpace(role))]; ok {
					next.ServeHTTP(w, r)
					return
				}
			}
			writeAuthError(w, http.StatusForbidden, "you do not have permission to access this resource")
		})
	}
}

// RequirePrivilege allows a principal holding any of codes. It runs after RequireCurrentUser,
// which loads the current privileges for every request.
func RequirePrivilege(codes ...string) func(http.Handler) http.Handler {
	if len(codes) == 0 {
		// An empty list would let everyone through.
		panic("middleware.RequirePrivilege: at least one privilege is required")
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := PrincipalFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "authentication is required")
				return
			}
			for _, held := range principal.Privileges {
				for _, code := range codes {
					if strings.EqualFold(strings.TrimSpace(held), code) {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			writeAuthError(w, http.StatusForbidden, "you do not have permission to access this resource")
		})
	}
}

// WithPrincipal returns a context carrying principal.
func WithPrincipal(ctx context.Context, principal model.Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

func PrincipalFromContext(ctx context.Context) (model.Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(model.Principal)
	return principal, ok
}

func writeAuthError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
