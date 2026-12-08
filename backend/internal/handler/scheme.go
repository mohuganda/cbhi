package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type createSchemeRequest struct {
	SchemeCode         string  `json:"scheme_code"`
	Name               string  `json:"name"`
	SchemeType         string  `json:"scheme_type"`
	Description        *string `json:"description"`
	RegistrationNumber *string `json:"registration_number"`
	StartDate          *string `json:"start_date"`
	EndDate            *string `json:"end_date"`
	Status             string  `json:"status"`
	IsActive           *bool   `json:"is_active"`
	CreatedBy          *int64  `json:"created_by"`
	OrganisationID     int64   `json:"organisation_unit_id"`
	// Packages to register with a new scheme; each needs no scheme_id.
	Packages []createPolicyRequest `json:"packages"`
}

func (h *Handler) ListSchemes(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}

	page := positiveQueryInt(r, "page", 1, 1_000_000)
	pageSize := positiveQueryInt(r, "page_size", 25, 100)
	items, total, err := h.schemes.ListPage(r.Context(), principal.UserID, page, pageSize)
	if err != nil {
		slog.Error("list schemes", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list schemes"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "page": page, "page_size": pageSize, "total": total})
}

func (h *Handler) CreateScheme(w http.ResponseWriter, r *http.Request) { h.saveScheme(w, r, 0) }

func (h *Handler) UpdateScheme(w http.ResponseWriter, r *http.Request) {
	if _, ok := middleware.PrincipalFromContext(r.Context()); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "scheme id must be a positive integer"})
		return
	}
	h.saveScheme(w, r, id)
}

func (h *Handler) saveScheme(w http.ResponseWriter, r *http.Request, id int64) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	var request createSchemeRequest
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
	// created_by records the authenticated user's ID; a submitted value is ignored.
	request.CreatedBy = &principal.UserID
	request.SchemeCode = strings.TrimSpace(request.SchemeCode)
	request.Name = strings.TrimSpace(request.Name)
	request.SchemeType = strings.TrimSpace(request.SchemeType)
	request.Status = strings.ToUpper(strings.TrimSpace(request.Status))
	if request.Status == "" {
		request.Status = "ACTIVE"
	}
	if request.SchemeCode == "" || request.Name == "" || request.SchemeType == "" || request.OrganisationID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "scheme_code, name, scheme_type and organisation_unit_id are required"})
		return
	}
	if id == 0 {
		switch request.SchemeType {
		case "FACILITY", "COMMUNITY":
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "scheme_type must be FACILITY or COMMUNITY"})
			return
		}
		// Scheme registration dates follow Uganda's local calendar date.
		today := time.Now().In(time.FixedZone("EAT", 3*60*60)).Format("2006-01-02")
		request.StartDate = &today
	}
	startDate, err := optionalSchemeDate(request.StartDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "start_date must use YYYY-MM-DD"})
		return
	}
	endDate, err := optionalSchemeDate(request.EndDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "end_date must use YYYY-MM-DD"})
		return
	}
	if startDate != nil && endDate != nil && endDate.Before(*startDate) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "end_date cannot precede start_date"})
		return
	}
	if id > 0 && len(request.Packages) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "packages can only be sent when registering a scheme"})
		return
	}
	packages := make([]model.Policy, 0, len(request.Packages))
	for i, pkg := range request.Packages {
		if pkg.SchemeID != 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("package %d: leave scheme_id out; the package joins the new scheme", i+1)})
			return
		}
		pkg.CreatedBy = principal.Username
		item, err := preparePolicy(pkg)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("package %d: %v", i+1, err)})
			return
		}
		packages = append(packages, *item)
	}
	allowed, err := h.schemes.CanAccessOrganisation(r.Context(), principal.UserID, request.OrganisationID)
	if err != nil {
		slog.Error("check scheme organisation access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check organisation access"})
		return
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "you do not have access to this organisation"})
		return
	}
	item := &model.Scheme{ID: id, SchemeCode: request.SchemeCode, Name: request.Name, SchemeType: request.SchemeType, Description: trimNullable(request.Description), RegistrationNumber: trimNullable(request.RegistrationNumber), StartDate: startDate, EndDate: endDate, Status: request.Status, IsActive: boolValue(request.IsActive, true), CreatedBy: request.CreatedBy, OrganisationID: request.OrganisationID, Packages: packages}
	var created *model.Scheme
	if id > 0 {
		created, err = h.schemes.Update(r.Context(), principal.UserID, item)
	} else {
		created, err = h.schemes.Create(r.Context(), item)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "scheme not found or outside your organisations"})
			return
		}
		var packageErr *repository.PackageError
		if errors.As(err, &packageErr) {
			message := "the package code may already exist or a value is invalid"
			if errors.Is(err, repository.ErrPackageServiceUnavailable) {
				message = repository.ErrPackageServiceUnavailable.Error()
			}
			var pgErr *pgconn.PgError
			if errors.Is(err, repository.ErrPackageServiceUnavailable) || errors.As(err, &pgErr) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("Package %d (%s): %s. The scheme was not registered.", packageErr.Index+1, packageErr.Code, message)})
				return
			}
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "23505" || pgErr.Code == "23503" || pgErr.Code == "23514" || pgErr.Code == "22001") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Check the scheme code, organisation and field values; the code may already exist or a value is invalid"})
			return
		}
		slog.Error("save scheme", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save scheme"})
		return
	}
	if id > 0 {
		writeJSON(w, http.StatusOK, created)
	} else {
		writeJSON(w, http.StatusCreated, created)
	}
}

func optionalSchemeDate(value *string) (*time.Time, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	parsed, err := parseDate(strings.TrimSpace(*value))
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func (h *Handler) ListSchemeOrganisationUnits(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	units, err := h.schemes.ListOrganisationUnits(r.Context(), principal.UserID)
	if err != nil {
		slog.Error("list scheme organisation units", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list scheme organisations"})
		return
	}
	writeJSON(w, http.StatusOK, units)
}
