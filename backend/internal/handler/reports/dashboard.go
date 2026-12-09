package reports

import (
	"encoding/json"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/repository/reports"
	"log/slog"
	"net/http"
	"time"
)

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	start, err := time.Parse("2006-01-02", r.URL.Query().Get("start"))
	end, endErr := time.Parse("2006-01-02", r.URL.Query().Get("end"))
	if err != nil || endErr != nil || end.Before(start) || end.After(time.Now()) || end.Sub(start) > 366*24*time.Hour {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Select a valid reporting period of up to one year, ending today or earlier."})
		return
	}
	units, err := reports.DashboardHierarchy(r.Context(), h.db, principal.UserID)
	if err != nil {
		slog.Error("dashboard hierarchy", "error", err)
		writeJSON(w, 500, map[string]string{"error": "Could not load reporting hierarchy"})
		return
	}
	metrics, err := reports.Dashboard(r.Context(), h.db, principal.UserID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		slog.Error("dashboard metrics", "error", err)
		writeJSON(w, 500, map[string]string{"error": "Could not load performance indicators"})
		return
	}
	implementing, err := reports.DashboardImplementingFacilities(r.Context(), h.db, principal.UserID)
	if err != nil {
		slog.Error("dashboard implementing facilities", "error", err)
		writeJSON(w, 500, map[string]string{"error": "Could not load implementing facilities"})
		return
	}
	facilityGroups, err := reports.DashboardFacilityGroups(r.Context(), h.db, principal.UserID)
	if err != nil {
		slog.Error("dashboard facility groups", "error", err)
		writeJSON(w, 500, map[string]string{"error": "Could not load facility groups"})
		return
	}
	type row struct {
		reports.DashboardUnit
		Trend        json.RawMessage `json:"trend"`
		Demographics json.RawMessage `json:"demographics"`
	}
	rows := make([]row, 0, len(metrics))
	for _, metric := range metrics {
		rows = append(rows, row{metric, json.RawMessage(metric.Trend), json.RawMessage(metric.Demographics)})
	}
	writeJSON(w, 200, map[string]any{"units": units, "metrics": rows, "implementing_facilities": implementing, "facility_groups": facilityGroups})
}
