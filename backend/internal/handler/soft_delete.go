package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type SoftDeleter interface {
	Delete(context.Context, string, any, int64) error
}

func NewWithSoftDeleter(deleter SoftDeleter) *Handler {
	return &Handler{softDeleter: deleter, grants: anyGrant{}, userScope: anyUser{}}
}

func (h *Handler) DeleteResource(resource string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := middleware.PrincipalFromContext(r.Context())
		if !ok {
			writeJSON(w, 401, map[string]string{"error": "authentication is required"})
			return
		}
		var key any
		if resource == "users" {
			var uuid pgtype.UUID
			if err := uuid.Scan(r.PathValue("uuid")); err != nil || !uuid.Valid {
				writeJSON(w, 400, map[string]string{"error": "invalid user UUID"})
				return
			}
			if rejectSelf(w, r, uuid, "you cannot delete your own account") {
				return
			}
			if !h.requireManageableUser(w, r, uuid) {
				return
			}
			key = uuid
		} else {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil || id <= 0 {
				writeJSON(w, 400, map[string]string{"error": "id must be a positive integer"})
				return
			}
			key = id
		}
		err := h.softDeleter.Delete(r.Context(), resource, key, principal.UserID)
		if errors.Is(err, repository.ErrDeleteNotFound) {
			writeJSON(w, 404, map[string]string{"error": err.Error()})
			return
		}
		if errors.Is(err, repository.ErrLastAdministrator) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		if err != nil {
			slog.Error("soft delete", "resource", resource, "error", err)
			writeJSON(w, 500, map[string]string{"error": "could not delete record"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"is_current": false})
	}
}

// RequireCurrentUser rejects deleted or inactive accounts and replaces the token's roles
// with the current ones, so role checks after it honour revocation.
func (h *Handler) RequireCurrentUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := middleware.PrincipalFromContext(r.Context())
		if !ok {
			writeJSON(w, 401, map[string]string{"error": "authentication is required"})
			return
		}
		if h.accounts == nil {
			writeJSON(w, 503, map[string]string{"error": "account store is unavailable"})
			return
		}
		active, err := h.accounts.IsActiveAccount(r.Context(), principal.UserID)
		if err != nil {
			slog.Error("check current user", "error", err)
			writeJSON(w, 500, map[string]string{"error": "could not verify account"})
			return
		}
		if !active {
			writeJSON(w, 401, map[string]string{"error": "account is no longer active"})
			return
		}
		roles, err := h.accounts.ListActiveRoleCodes(r.Context(), principal.UserID)
		if err != nil {
			slog.Error("load current user roles", "error", err)
			writeJSON(w, 500, map[string]string{"error": "could not verify account"})
			return
		}
		principal.Roles = roles
		next.ServeHTTP(w, r.WithContext(middleware.WithPrincipal(r.Context(), principal)))
	})
}
