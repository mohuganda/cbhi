package handler

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"io"
	"log/slog"
	"net/http"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type loginRequest struct {
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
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
	result, err := h.auth.Login(r.Context(), request.Identifier, request.Password)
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
	// Privileges are not in the token, so they are loaded on every call and a
	// revoked privilege is gone on the next one.
	if h.privileges == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "privilege lookup is unavailable"})
		return
	}
	privileges, err := h.privileges.ListActivePrivilegeCodes(r.Context(), principal.UserID)
	if err != nil {
		slog.Error("load current user privileges", "user_id", principal.UserID, "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load privileges"})
		return
	}
	principal.Privileges = privileges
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
