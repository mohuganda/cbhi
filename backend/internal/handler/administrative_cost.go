package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type AdministrativeCostManager interface {
	List(context.Context, int64) ([]model.AdministrativeCost, error)
	Save(context.Context, int64, string, float64) (*model.AdministrativeCost, error)
}

func NewWithAdministrativeCosts(costs AdministrativeCostManager) *Handler {
	return &Handler{administrativeCosts: costs}
}

func (h *Handler) ListAdministrativeCosts(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return
	}
	costs, err := h.administrativeCosts.List(r.Context(), principal.UserID)
	if err != nil {
		slog.Error("list administrative costs", "error", err)
		writeJSON(w, 500, map[string]string{"error": "Could not load administrative costs"})
		return
	}
	writeJSON(w, 200, costs)
}

func (h *Handler) SaveAdministrativeCost(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return
	}
	var request struct {
		Month   string                  `json:"month"`
		Amount  *float64                `json:"amount"`
		Details *model.FinancialDetails `json:"details"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, 400, map[string]string{"error": "Invalid request body"})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, 400, map[string]string{"error": "Request body must contain one JSON object"})
		return
	}
	month, err := time.Parse("2006-01", request.Month)
	if err != nil || month.Year() < 1 || month.After(time.Now()) {
		writeJSON(w, 400, map[string]string{"error": "Select the current month or an earlier month using YYYY-MM"})
		return
	}
	if request.Amount == nil || math.IsNaN(*request.Amount) || math.IsInf(*request.Amount, 0) || *request.Amount < 0 || *request.Amount > 999999999999.99 || !administrativeCostPrecision(*request.Amount) {
		writeJSON(w, 400, map[string]string{"error": "Enter an amount between 0 and 999999999999.99 UGX, with at most two decimal places"})
		return
	}
	if request.Details != nil {
		if err := validateFinancialDetails(request.Details, request.Month); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	if request.Details != nil && request.Details.Costs != nil {
		var cents float64
		for _, entry := range request.Details.Costs {
			cents += math.Round(*entry.Amount * 100)
		}
		total := cents / 100
		if total > 999999999999.99 {
			writeJSON(w, 400, map[string]string{"error": "Total administration costs exceed the allowed amount"})
			return
		}
		request.Amount = &total
	}
	var cost *model.AdministrativeCost
	if request.Details != nil {
		store, ok := h.administrativeCosts.(interface {
			SaveDetails(context.Context, int64, string, float64, *model.FinancialDetails) (*model.AdministrativeCost, error)
		})
		if !ok {
			writeJSON(w, 500, map[string]string{"error": "Financial capture is unavailable"})
			return
		}
		cost, err = store.SaveDetails(r.Context(), principal.UserID, request.Month, *request.Amount, request.Details)
	} else {
		cost, err = h.administrativeCosts.Save(r.Context(), principal.UserID, request.Month, *request.Amount)
	}
	if errors.Is(err, repository.ErrAdministrativeCostOrganisation) || errors.Is(err, repository.ErrFinancialContext) {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		slog.Error("save administrative cost", "error", err)
		writeJSON(w, 500, map[string]string{"error": "Could not save administrative cost"})
		return
	}
	writeJSON(w, 200, cost)
}

func administrativeCostPrecision(amount float64) bool {
	value := strconv.FormatFloat(amount, 'f', -1, 64)
	point := strings.IndexByte(value, '.')
	return point < 0 || len(value)-point-1 <= 2
}

func validateFinancialDetails(d *model.FinancialDetails, _ string) error {
	if d.RecordID < 0 {
		return errors.New("Invalid financial record")
	}
	validAmount := func(v *float64) bool {
		return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) && *v >= 0 && *v <= 999999999999.99 && administrativeCostPrecision(*v)
	}
	validType := func(value string) bool { return value == "Airtime" || value == "Transport" || value == "Mobilization" }
	if d.Costs != nil {
		if len(d.Costs) == 0 || len(d.Costs) > 100 {
			return errors.New("Enter between 1 and 100 cost entries")
		}
		for _, entry := range d.Costs {
			if entry.Type == "Other" {
				description := strings.TrimSpace(entry.Description)
				if description == "" || len([]rune(description)) > 250 {
					return errors.New("Specify the other cost in 250 characters or fewer")
				}
			} else if !validType(entry.Type) {
				return errors.New("Select Airtime, Transport, Mobilization or Other as the cost type")
			}
			if !validAmount(entry.Amount) {
				return errors.New("Enter a valid cost amount in UGX with at most two decimal places")
			}
		}
	} else if !validType(d.CostType) {
		return errors.New("Select Airtime, Transport or Mobilization as the cost type")
	}
	if !validAmount(d.HRCost) {
		return errors.New("HR costs must be non-negative UGX amounts with at most two decimal places")
	}
	if len(d.Revenues) > 100 {
		return errors.New("Enter no more than 100 revenue entries")
	}
	for _, r := range d.Revenues {
		switch r.Type {
		case "Premiums", "Grants", "Subsidies", "Donations":
		default:
			return errors.New("Select a valid revenue type")
		}
		if r.Category != "Financial" && r.Category != "In kind" {
			return errors.New("Select Financial or In kind")
		}
		switch r.Source {
		case "GoU", "USG", "Other":
		default:
			return errors.New("Select a valid revenue source")
		}
		if r.Source == "Other" && strings.TrimSpace(r.EntityName) == "" {
			return errors.New("Enter the other revenue source entity name")
		}
		if len(r.EntityName) > 250 || len(r.Description) > 2000 {
			return errors.New("Revenue entity or description is too long")
		}
		if !validAmount(r.Amount) {
			return errors.New("Enter a valid revenue amount or in-kind value in UGX")
		}
		if r.Category == "In kind" && strings.TrimSpace(r.Description) == "" {
			return errors.New("Describe the in-kind contribution")
		}
	}
	return nil
}

func (h *Handler) DeleteAdministrativeCost(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "Invalid financial record ID"})
		return
	}
	store, ok := h.administrativeCosts.(interface {
		Delete(context.Context, int64, int64) (bool, error)
	})
	if !ok {
		writeJSON(w, 500, map[string]string{"error": "Financial record deletion is unavailable"})
		return
	}
	deleted, err := store.Delete(r.Context(), principal.UserID, id)
	if err != nil {
		slog.Error("delete financial record", "error", err)
		writeJSON(w, 500, map[string]string{"error": "Could not delete financial record"})
		return
	}
	if !deleted {
		writeJSON(w, 404, map[string]string{"error": "Financial record not found or not accessible"})
		return
	}
	writeJSON(w, 200, map[string]bool{"deleted": true})
}
