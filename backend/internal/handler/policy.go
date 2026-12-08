package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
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

type createPolicyRequest struct {
	Services      []model.PolicyService `json:"services"`
	Premiums      []model.PolicyPremium `json:"premiums"`
	PolicyCode    string                `json:"policy_code"`
	Name          string                `json:"name"`
	Description   *string               `json:"description"`
	SchemeID      int64                 `json:"scheme_id"`
	EffectiveDate string                `json:"effective_date"`
	ExpiryDate    *string               `json:"expiry_date"`
	Status        string                `json:"status"`
	CreatedBy     string                `json:"created_by"`
	UpdatedBy     string                `json:"updated_by"`
}

func (h *Handler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	items, err := h.policies.List(r.Context(), principal.UserID)
	if err != nil {
		slog.Error("list policies", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list policies"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) GetPolicy(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy id must be a positive integer"})
		return
	}
	item, err := h.policies.FindVisibleByID(r.Context(), principal.UserID, id)
	if errors.Is(err, repository.ErrPolicyNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "policy not found"})
		return
	}
	if err != nil {
		slog.Error("get policy", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to get policy"})
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) CreatePolicy(w http.ResponseWriter, r *http.Request) { h.savePolicy(w, r, 0) }
func (h *Handler) UpdatePolicy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "invalid package id"})
		return
	}
	h.savePolicy(w, r, id)
}
func (h *Handler) savePolicy(w http.ResponseWriter, r *http.Request, id int64) {
	var request createPolicyRequest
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
	if author, ok := actor(w, r); ok {
		request.CreatedBy = author
	} else {
		return
	}
	if id > 0 {
		principal, ok := middleware.PrincipalFromContext(r.Context())
		if !ok {
			writeJSON(w, 401, map[string]string{"error": "authentication is required"})
			return
		}
		existing, err := h.policies.FindByID(r.Context(), id)
		if errors.Is(err, repository.ErrPolicyNotFound) {
			writeJSON(w, 404, map[string]string{"error": "package not found"})
			return
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "could not load package"})
			return
		}
		schemes, _, err := h.schemes.ListPage(r.Context(), principal.UserID, 1, 1000000)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "could not verify scheme access"})
			return
		}
		allowed := map[int64]bool{}
		for _, s := range schemes {
			allowed[s.ID] = true
		}
		if !allowed[existing.SchemeID] || !allowed[request.SchemeID] {
			writeJSON(w, 403, map[string]string{"error": "package scheme is outside your organisations"})
			return
		}
	}
	if request.SchemeID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy_code, name and scheme_id are required"})
		return
	}
	item, err := preparePolicy(request)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	item.ID = id
	save := h.policies.Create
	if id > 0 {
		save = h.policies.Update
	}
	created, err := save(r.Context(), item)
	if err != nil {
		if errors.Is(err, repository.ErrPackageServiceUnavailable) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "23505" || pgErr.Code == "23514" || pgErr.Code == "22003") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Check the package code, scheme, services and premium values; a reference is invalid, a value is out of range, or the package already exists"})
			return
		}
		slog.Error("create policy", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create policy"})
		return
	}
	if id > 0 {
		writeJSON(w, http.StatusOK, created)
	} else {
		writeJSON(w, http.StatusCreated, created)
	}
}

// preparePolicy checks a package request and turns it into the package to save.
// It does not check scheme_id, which a package registered with its scheme lacks.
func preparePolicy(request createPolicyRequest) (*model.Policy, error) {
	request.PolicyCode = strings.TrimSpace(request.PolicyCode)
	request.Name = strings.TrimSpace(request.Name)
	request.Status = strings.ToUpper(strings.TrimSpace(request.Status))
	if request.Status == "" {
		request.Status = "ACTIVE"
	}
	if request.PolicyCode == "" || request.Name == "" {
		return nil, errors.New("policy_code, name and scheme_id are required")
	}
	effectiveDate, err := parseDate(request.EffectiveDate)
	if err != nil {
		return nil, errors.New("effective_date must use YYYY-MM-DD")
	}
	expiryDate, err := parseOptionalDate(request.ExpiryDate)
	if err != nil {
		return nil, errors.New("expiry_date must use YYYY-MM-DD")
	}
	if expiryDate != nil && expiryDate.Before(effectiveDate) {
		return nil, errors.New("expiry_date cannot precede effective_date")
	}
	for i := range request.Premiums {
		request.Premiums[i].EffectiveDate = time.Now().In(time.FixedZone("EAT", 3*60*60)).Format("2006-01-02")
		request.Premiums[i].ExpiryDate = nil
		request.Premiums[i].Status = "ACTIVE"
	}
	if err := validatePolicyBenefits(request.Services, request.Premiums); err != nil {
		return nil, err
	}
	return &model.Policy{Services: request.Services, Premiums: request.Premiums, PolicyCode: request.PolicyCode, Name: request.Name, Description: trimNullable(request.Description), SchemeID: request.SchemeID, EffectiveDate: effectiveDate, ExpiryDate: expiryDate, Status: request.Status, CreatedBy: request.CreatedBy}, nil
}

func validPolicyAmount(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 && value <= 9999999999999.99 && math.Abs(value*100-math.Round(value*100)) < 0.001
}

func validatePolicyBenefits(services []model.PolicyService, premiums []model.PolicyPremium) error {
	if len(services) == 0 || len(premiums) != 1 {
		return errors.New("at least one service and exactly one premium are required")
	}
	seen := map[int64]bool{}
	for i := range services {
		s := &services[i]
		if s.ServiceID <= 0 || seen[s.ServiceID] {
			return fmt.Errorf("service %d: select a valid, unique service", i+1)
		}
		seen[s.ServiceID] = true
		if s.CoveragePercentage == nil {
			v := 100.0
			s.CoveragePercentage = &v
		}
		if (s.UnitPrice != nil && !validPolicyAmount(*s.UnitPrice)) || !validPolicyAmount(*s.CoveragePercentage) || *s.CoveragePercentage > 100 || !validPolicyAmount(s.CopaymentAmount) || (s.AmountLimit != nil && !validPolicyAmount(*s.AmountLimit)) || (s.QuantityLimit != nil && *s.QuantityLimit <= 0) || s.WaitingPeriodDays < 0 {
			return fmt.Errorf("service %d: invalid coverage, copayment, limits or waiting period", i+1)
		}
		s.Status = strings.ToUpper(strings.TrimSpace(s.Status))
		if s.Status == "" {
			s.Status = "ACTIVE"
		}
		if len(s.Status) > 50 {
			return errors.New("service status exceeds 50 characters")
		}
	}
	for i := range premiums {
		p := &premiums[i]
		if p.PremiumAmount == nil || !validPolicyAmount(*p.PremiumAmount) || p.MaxDependants < 0 {
			return fmt.Errorf("premium %d: amount is required and amount and dependants must be nonnegative", i+1)
		}
		p.PaymentFrequency = strings.ToUpper(strings.TrimSpace(p.PaymentFrequency))
		switch p.PaymentFrequency {
		case "MONTHLY", "QUARTERLY", "SEMI_ANNUALLY", "ANNUALLY":
		default:
			return fmt.Errorf("premium %d: invalid payment frequency", i+1)
		}
		start, err := parseDate(p.EffectiveDate)
		if err != nil {
			return fmt.Errorf("premium %d: effective date must use YYYY-MM-DD", i+1)
		}
		end, err := parseOptionalDate(p.ExpiryDate)
		if err != nil || (end != nil && end.Before(start)) {
			return fmt.Errorf("premium %d: invalid expiry date", i+1)
		}
		if end == nil {
			p.ExpiryDate = nil
		}
		p.Status = strings.ToUpper(strings.TrimSpace(p.Status))
		if p.Status == "" {
			p.Status = "ACTIVE"
		}
		if len(p.Status) > 50 {
			return errors.New("premium status exceeds 50 characters")
		}
	}
	return nil
}

func (h *Handler) ListServices(w http.ResponseWriter, r *http.Request) {
	items, err := repository.NewPolicyRepository(h.db).ListServices(r.Context())
	if err != nil {
		slog.Error("list services", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list services"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) ListSchemeServices(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "scheme id must be a positive integer"})
		return
	}
	items, err := repository.NewPolicyRepository(h.db).ListSchemeServices(r.Context(), principal.UserID, id)
	if err != nil {
		slog.Error("list scheme services", "error", err)
		writeJSON(w, 500, map[string]string{"error": "could not load provider services"})
		return
	}
	writeJSON(w, 200, items)
}

// ListOrganisationServices lists the services a package may include when it is
// registered together with a new scheme at this organisation unit.
func (h *Handler) ListOrganisationServices(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "authentication is required"})
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "organisation unit id must be a positive integer"})
		return
	}
	allowed, err := h.schemes.CanAccessOrganisation(r.Context(), principal.UserID, id)
	if err != nil {
		slog.Error("check organisation services access", "error", err)
		writeJSON(w, 500, map[string]string{"error": "failed to check organisation access"})
		return
	}
	if !allowed {
		writeJSON(w, 403, map[string]string{"error": "you do not have access to this organisation"})
		return
	}
	items, err := repository.NewPolicyRepository(h.db).ListOrganisationServices(r.Context(), id)
	if err != nil {
		slog.Error("list organisation services", "error", err)
		writeJSON(w, 500, map[string]string{"error": "could not load provider services"})
		return
	}
	writeJSON(w, 200, items)
}
