package handler

import (
	"log/slog"
	"net/http"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

func (h *Handler) ListOrganisationHierarchyScope(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	units, err := h.organisationAccess.AccessibleUnits(r.Context(), principal.UserID)
	if err != nil {
		slog.Error("list accessible organisation units", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list accessible organisation units"})
		return
	}
	writeJSON(w, http.StatusOK, units)
}
