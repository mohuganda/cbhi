package handler

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

type ProviderServiceManager interface {
	Providers(context.Context, int64) ([]model.ProviderOption, error)
	List(context.Context, int64) ([]model.ProviderService, error)
	Create(context.Context, int64, string, model.CreateProviderService) (*model.ProviderService, error)
}

func NewWithProviderServiceManager(manager ProviderServiceManager) *Handler {
	return &Handler{providerServices: manager}
}
func (h *Handler) ListUserProviders(w http.ResponseWriter, r *http.Request) {
	p, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return
	}
	items, err := h.providerServices.Providers(r.Context(), p.UserID)
	if err != nil {
		providerServiceError(w, err)
		return
	}
	writeJSON(w, 200, items)
}
func (h *Handler) ListProviderServices(w http.ResponseWriter, r *http.Request) {
	p, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return
	}
	items, err := h.providerServices.List(r.Context(), p.UserID)
	if err != nil {
		providerServiceError(w, err)
		return
	}
	writeJSON(w, 200, items)
}
func (h *Handler) CreateProviderService(w http.ResponseWriter, r *http.Request) {
	p, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return
	}
	var input model.CreateProviderService
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&input); err != nil {
		writeBodyError(w, err, "invalid request body")
		return
	}
	if err := d.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeBodyError(w, err, "request must contain one JSON object")
		return
	}
	input.ServiceName = strings.TrimSpace(input.ServiceName)
	input.ServiceCode = strings.TrimSpace(input.ServiceCode)
	input.ServiceType = strings.TrimSpace(input.ServiceType)
	if input.ProviderID <= 0 || input.ServiceID < 0 || input.ServiceCost == nil || !validPolicyAmount(*input.ServiceCost) {
		writeJSON(w, 400, map[string]string{"error": "provider and non-negative service cost with at most two decimal places are required"})
		return
	}
	if input.ServiceID == 0 && (input.ServiceName == "" || input.ServiceCode == "" || input.ServiceType == "") {
		writeJSON(w, 400, map[string]string{"error": "service name, code and type are required for a new service"})
		return
	}
	if input.ServiceID > 0 && (input.ServiceName != "" || input.ServiceCode != "" || input.ServiceType != "" || input.Description != nil) {
		writeJSON(w, 400, map[string]string{"error": "select an existing service or provide a new service, not both"})
		return
	}
	start, err := parseDate(input.EffectiveFrom)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "effective_from must use YYYY-MM-DD"})
		return
	}
	end, err := parseOptionalDate(input.EffectiveTo)
	if err != nil || (end != nil && end.Before(start)) {
		writeJSON(w, 400, map[string]string{"error": "effective_to must be a valid date on or after effective_from"})
		return
	}
	if end == nil {
		input.EffectiveTo = nil
	}
	item, err := h.providerServices.Create(r.Context(), p.UserID, p.Username, input)
	if err != nil {
		providerServiceError(w, err)
		return
	}
	writeJSON(w, 201, item)
}
func providerServiceError(w http.ResponseWriter, err error) {
	if errors.Is(err, repository.ErrProviderOutsideScope) {
		writeJSON(w, 403, map[string]string{"error": err.Error()})
		return
	}
	if errors.Is(err, repository.ErrServiceUnavailable) {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" {
			writeJSON(w, 409, map[string]string{"error": "service code or provider/service effective date already exists"})
			return
		}
		if pgErr.Code == "23514" || pgErr.Code == "23503" || pgErr.Code == "22001" || pgErr.Code == "22003" {
			writeJSON(w, 400, map[string]string{"error": "check the service details, references and cost"})
			return
		}
	}
	slog.Error("provider services", "error", err)
	writeJSON(w, 500, map[string]string{"error": "could not process provider services"})
}
