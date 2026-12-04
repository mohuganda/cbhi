package handler

import (
	"errors"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"log/slog"
	"net/http"
	"strconv"
)

func (h *Handler) ListEnrollmentPolicies(w http.ResponseWriter, r *http.Request) {
	p, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return
	}
	items, err := h.policies.ListEnrollmentPolicies(r.Context(), p.UserID)
	if err != nil {
		slog.Error("list enrollment packages", "error", err)
		writeJSON(w, 500, map[string]string{"error": "could not load enrollment packages"})
		return
	}
	writeJSON(w, 200, items)
}
func (h *Handler) requireEnrollmentPolicy(w http.ResponseWriter, r *http.Request, policyID int64) bool {
	p, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.policies == nil {
		// Fail closed rather than skip the check when no checker is configured.
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "package access check is unavailable"})
		return false
	}
	allowed, err := h.policies.CanEnrollPolicy(r.Context(), p.UserID, policyID)
	if err != nil {
		slog.Error("check enrollment package access", "error", err)
		writeJSON(w, 500, map[string]string{"error": "could not verify package access"})
		return false
	}
	if !allowed {
		writeJSON(w, 403, map[string]string{"error": "package must be active and belong to a scheme under your assigned organisations"})
		return false
	}
	return true
}

// Enrollment exposes only premium information after checking package scope.
func (h *Handler) GetEnrollmentPremium(w http.ResponseWriter, r *http.Request) {
	if _, ok := middleware.PrincipalFromContext(r.Context()); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "package id must be a positive integer"})
		return
	}
	if !h.requireEnrollmentPolicy(w, r, id) {
		return
	}
	item, err := h.policies.FindByID(r.Context(), id)
	if errors.Is(err, repository.ErrPolicyNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "package not found"})
		return
	}
	if err != nil {
		slog.Error("load enrollment premium", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load enrollment premium"})
		return
	}
	premiums := item.Premiums
	if premiums == nil {
		premiums = []model.PolicyPremium{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"premiums": premiums})
}
