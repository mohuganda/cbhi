package handler

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type loginRequest struct {
	Identifier     string `json:"identifier"`
	Password       string `json:"password"`
	ReplaceSession bool   `json:"replace_session"`
}

// sessionEndedMessages tell a signed-out device why, by revoke reason.
var sessionEndedMessages = map[string]string{
	"signed_in_elsewhere": "You were signed out because your account was used to sign in on another device.",
	"password_changed":    "You were signed out because your password was changed.",
	"password_reset":      "An administrator reset your password. Sign in with the temporary password they gave you.",
	"revoked_by_admin":    "An administrator signed you out.",
	"account_deactivated": "Your account is no longer active.",
	"account_inactive":    "Your account is no longer active.",
	"logout":              "You have signed out.",
	"expired":             "Your session has expired. Please sign in again.",
}

// writeSessionEnded answers 401 with a message and a SESSION_<REASON> code.
func writeSessionEnded(w http.ResponseWriter, reason string) {
	message, ok := sessionEndedMessages[reason]
	if !ok {
		reason, message = "expired", sessionEndedMessages["expired"]
	}
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": message, "code": "SESSION_" + strings.ToUpper(reason)})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return
	}
	result, err := h.auth.Login(r.Context(), model.LoginRequest{
		Identifier: request.Identifier, Password: request.Password,
		UserAgent: r.UserAgent(), ReplaceSession: request.ReplaceSession,
	})
	var active *service.SessionActiveError
	if errors.As(err, &active) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "This account is already signed in on another device.", "code": "SESSION_ACTIVE", "session": active.Session,
		})
		return
	}
	if errors.Is(err, service.ErrAuthenticationFailed) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		slog.Error("login", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "login failed"})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) CurrentUser(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	writeJSON(w, http.StatusOK, principal)
}

func (h *Handler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	refresher, available := h.auth.(interface {
		Refresh(context.Context, model.Principal) (*model.LoginResult, error)
	})
	if !available {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "session renewal is unavailable"})
		return
	}
	result, err := refresher.Refresh(r.Context(), principal)
	if errors.Is(err, service.ErrAuthenticationFailed) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "account is no longer active"})
		return
	}
	if err != nil {
		slog.Error("refresh token", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not renew session"})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	var request struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return
	}
	changer, available := h.auth.(interface {
		ChangePassword(context.Context, model.Principal, string, string) error
	})
	if !available {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "password updates are unavailable"})
		return
	}
	err := changer.ChangePassword(r.Context(), principal, request.CurrentPassword, request.NewPassword)
	if errors.Is(err, service.ErrInvalidPassword) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if errors.Is(err, service.ErrAuthenticationFailed) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "current password is incorrect"})
		return
	}
	if err != nil {
		slog.Error("change password", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not change password"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Password updated successfully."})
}

// Logout ends the caller's session; every token issued for it stops working.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	logout, available := h.auth.(interface {
		Logout(context.Context, model.Principal) error
	})
	if !available {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "sign-out is unavailable"})
		return
	}
	if err := logout.Logout(r.Context(), principal); err != nil {
		slog.Error("logout", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not sign out"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RevokeUserSessions signs another user out everywhere.
func (h *Handler) RevokeUserSessions(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	var target pgtype.UUID
	if err := target.Scan(r.PathValue("uuid")); err != nil || !target.Valid {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid user UUID"})
		return
	}
	if principal.UserUUID == target.String() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "use sign out to end your own session"})
		return
	}
	if h.sessions == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "session store is unavailable"})
		return
	}
	ended, err := h.sessions.RevokeUserSessions(r.Context(), target, principal.UserID, "revoked_by_admin")
	if err != nil {
		slog.Error("revoke user sessions", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not end sessions"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"sessions_ended": ended})
}
