package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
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
}

func (h *Handler) CreateOrganisation(w http.ResponseWriter, r *http.Request) {
	var request createOrganisationRequest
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
		RegistrationDate: registrationDate, CreatedBy: request.CreatedBy,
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
