package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

func (h *Handler) ListOrganisations(w http.ResponseWriter, r *http.Request) {
	page := positiveQueryInt(r, "page", 1, 1_000_000)
	pageSize := positiveQueryInt(r, "page_size", 25, 100)
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	items, total, err := h.organisations.ListPage(r.Context(), principal.UserID, page, pageSize)
	if err != nil {
		slog.Error("list organisations", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list organisations"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "page": page, "page_size": pageSize, "total": total})
}

type createOrganisationRequest struct {
	Code                    string  `json:"code"`
	Name                    string  `json:"name"`
	TypeID                  int64   `json:"type_id"`
	ParentID                *int64  `json:"parent"`
	LocationID              *int64  `json:"location"`
	RegistrationNumber      *string `json:"registration_number"`
	TaxIdentificationNumber *string `json:"tax_identification_number"`
	PhoneNumber             *string `json:"phone_number"`
	Email                   *string `json:"email"`
	RegistrationDate        *string `json:"registration_date"`
	CreatedBy               string  `json:"created_by"`
	OrganisationUnitID      *int64  `json:"organisation_unit_id"`
}

func (h *Handler) CreateOrganisation(w http.ResponseWriter, r *http.Request) {
	var request createOrganisationRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeBodyError(w, err, "invalid request body")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeBodyError(w, err, "request body must contain one JSON object")
		return
	}
	request.Code = strings.TrimSpace(request.Code)
	request.Name = strings.TrimSpace(request.Name)
	var ok bool
	if request.CreatedBy, ok = actor(w, r); !ok {
		return
	}
	if request.Code == "" || request.Name == "" || request.TypeID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code, name and type_id are required"})
		return
	}
	if request.OrganisationUnitID != nil && !h.requireUnitInScope(w, r, *request.OrganisationUnitID) {
		return
	}
	var registrationDate *time.Time
	if request.RegistrationDate != nil && strings.TrimSpace(*request.RegistrationDate) != "" {
		parsed, err := parseDate(strings.TrimSpace(*request.RegistrationDate))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "registration_date must use YYYY-MM-DD"})
			return
		}
		registrationDate = &parsed
	}
	if request.Email != nil && strings.TrimSpace(*request.Email) != "" {
		emailValue := strings.ToLower(strings.TrimSpace(*request.Email))
		address, err := mail.ParseAddress(emailValue)
		if err != nil || address.Address != emailValue {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "email is invalid"})
			return
		}
		request.Email = &emailValue
	}
	created, err := h.organisations.Create(r.Context(), &model.Organisation{
		Code: request.Code, Name: request.Name, TypeID: request.TypeID,
		ParentID: request.ParentID, LocationID: request.LocationID,
		RegistrationNumber:      trimNullable(request.RegistrationNumber),
		TaxIdentificationNumber: trimNullable(request.TaxIdentificationNumber),
		PhoneNumber:             trimNullable(request.PhoneNumber), Email: trimNullable(request.Email),
		RegistrationDate: registrationDate, CreatedBy: request.CreatedBy, OrganisationUnitID: request.OrganisationUnitID,
	})
	if err != nil {
		slog.Error("create organisation", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create organisation"})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) ListOrganisationTypes(w http.ResponseWriter, r *http.Request) {
	items, err := h.organisations.ListTypes(r.Context())
	if err != nil {
		slog.Error("list organisation types", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list organisation types"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func trimNullable(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// SetOrganisationUnit moves an organisation to another unit; both must be in the caller's scope.
func (h *Handler) SetOrganisationUnit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a positive integer"})
		return
	}
	var request struct {
		OrganisationUnitID int64 `json:"organisation_unit_id"`
	}
	if !decodeOne(w, r, &request) {
		return
	}
	updatedBy, ok := actor(w, r)
	if !ok {
		return
	}
	if request.OrganisationUnitID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "organisation_unit_id is required"})
		return
	}
	if !h.requireUnitInScope(w, r, request.OrganisationUnitID) {
		return
	}
	principal, _ := middleware.PrincipalFromContext(r.Context())
	err = h.organisations.SetUnit(r.Context(), principal.UserID, id, request.OrganisationUnitID, updatedBy)
	if errors.Is(err, repository.ErrOrganisationNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		slog.Error("set organisation unit", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to move organisation"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"id": id, "organisation_unit_id": request.OrganisationUnitID})
}

// requireUnitInScope writes 403 when the unit is outside the caller's scope.
func (h *Handler) requireUnitInScope(w http.ResponseWriter, r *http.Request, unitID int64) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.organisationAccess == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "organisation access check is unavailable"})
		return false
	}
	allowed, err := h.organisationAccess.CanAccessUnit(r.Context(), principal.UserID, unitID)
	if err != nil {
		slog.Error("check organisation access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check organisation access"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "organisation unit is outside your access scope"})
		return false
	}
	return true
}
