package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type enrollPolicyMemberRequest struct {
	Payment                 *model.EnrollmentPayment `json:"payment"`
	MemberID                int64                    `json:"member_id"`
	RelationshipType        *int64                   `json:"relationship_type"`
	PrincipalPolicyMemberID *int64                   `json:"principal_policy_member_id"`
	IsPrincipal             *bool                    `json:"is_principal"`
	EffectiveDate           string                   `json:"effective_date"`
	ExpiryDate              *string                  `json:"expiry_date"`
	Status                  string                   `json:"status"`
	PolicyID                int64                    `json:"policy_id"`
	CreatedBy               string                   `json:"created_by"`
	UpdatedBy               string                   `json:"updated_by"`
}

func (h *Handler) EnrollPolicyMember(w http.ResponseWriter, r *http.Request) {
	var request enrollPolicyMemberRequest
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
	var ok bool
	if request.CreatedBy, ok = actor(w, r); !ok {
		return
	}
	request.Status = strings.TrimSpace(request.Status)
	if request.MemberID <= 0 || request.PolicyID <= 0 || request.Status == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member_id, policy_id and status are required"})
		return
	}
	if boolValue(request.IsPrincipal, false) {
		request.RelationshipType = nil
		request.PrincipalPolicyMemberID = nil
	} else if request.RelationshipType == nil || request.PrincipalPolicyMemberID == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "principal_policy_member_id and relationship_type are required for a non-principal member"})
		return
	}
	effectiveDate, err := parseDate(request.EffectiveDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "effective_date must use YYYY-MM-DD"})
		return
	}
	expiryDate, err := parseOptionalDate(request.ExpiryDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expiry_date must use YYYY-MM-DD"})
		return
	}
	if expiryDate != nil && expiryDate.Before(effectiveDate) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expiry_date cannot precede effective_date"})
		return
	}
	if !h.requireEnrollmentPolicy(w, r, request.PolicyID) {
		return
	}
	// The member must be in the caller's scope too: enrolment moves member access.
	if !h.requireAccessibleMember(w, r, request.MemberID, "") {
		return
	}
	if boolValue(request.IsPrincipal, false) {
		if err := request.Payment.Validate(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if request.Payment.PaymentStatus == "WAIVED" && !h.requireWaiver(w, r, request.PolicyID) {
			return
		}
	} else if request.Payment != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dependants are covered by the principal member's premium"})
		return
	}
	created, err := h.policyMembers.Enroll(r.Context(), &model.PolicyMember{Payment: request.Payment, MemberID: request.MemberID, RelationshipType: request.RelationshipType, PrincipalPolicyMemberID: request.PrincipalPolicyMemberID, IsPrincipal: boolValue(request.IsPrincipal, false), EffectiveDate: effectiveDate, ExpiryDate: expiryDate, Status: request.Status, PolicyID: request.PolicyID, CreatedBy: request.CreatedBy})
	if writeEnrollmentPaymentError(w, err) {
		return
	}
	if errors.Is(err, repository.ErrPolicyMemberAlreadyExists) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if errors.Is(err, repository.ErrInvalidPrincipalPolicyMember) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		slog.Error("enroll policy member", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to enroll member in policy"})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) ListPolicyPrincipals(w http.ResponseWriter, r *http.Request) {
	policyID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || policyID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy id must be a positive integer"})
		return
	}
	if !h.requireEnrollmentPolicy(w, r, policyID) {
		return
	}
	items, err := h.policyMembers.ListPrincipals(r.Context(), policyID)
	if err != nil {
		slog.Error("list policy principals", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list policy principals"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) ListMemberPolicyEnrollments(w http.ResponseWriter, r *http.Request) {
	memberID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || memberID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member id must be a positive integer"})
		return
	}
	items, err := h.policyMembers.ListByMember(r.Context(), memberID)
	if err != nil {
		slog.Error("list member policy enrollments", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list member policy enrollments"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) UpdatePolicyMember(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy member id must be a positive integer"})
		return
	}
	var request enrollPolicyMemberRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeBodyError(w, err, "invalid request body")
		return
	}
	var ok bool
	if request.UpdatedBy, ok = actor(w, r); !ok {
		return
	}
	request.Status = strings.TrimSpace(request.Status)
	if request.PolicyID <= 0 || request.Status == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy_id and status are required"})
		return
	}
	isPrincipal := boolValue(request.IsPrincipal, false)
	if isPrincipal {
		request.RelationshipType = nil
		request.PrincipalPolicyMemberID = nil
	} else if request.RelationshipType == nil || request.PrincipalPolicyMemberID == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "principal_policy_member_id and relationship_type are required for a non-principal member"})
		return
	}
	effectiveDate, err := parseDate(request.EffectiveDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "effective_date must use YYYY-MM-DD"})
		return
	}
	expiryDate, err := parseOptionalDate(request.ExpiryDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expiry_date must use YYYY-MM-DD"})
		return
	}
	if expiryDate != nil && expiryDate.Before(effectiveDate) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expiry_date cannot precede effective_date"})
		return
	}
	// Both the existing enrolment and the requested package must be in scope.
	if !h.requireAccessiblePolicyMember(w, r, id) {
		return
	}
	if !h.requireEnrollmentPolicy(w, r, request.PolicyID) {
		return
	}
	updated, err := h.policyMembers.Update(r.Context(), &model.PolicyMember{ID: id, RelationshipType: request.RelationshipType, PrincipalPolicyMemberID: request.PrincipalPolicyMemberID, IsPrincipal: isPrincipal, EffectiveDate: effectiveDate, ExpiryDate: expiryDate, Status: request.Status, PolicyID: request.PolicyID}, request.UpdatedBy)
	switch {
	case errors.Is(err, repository.ErrPolicyMemberAlreadyExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrInvalidPrincipalPolicyMember):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrPolicyMemberNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrPrincipalHasDependants), errors.Is(err, repository.ErrDependantLimitReached):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case err != nil:
		slog.Error("update policy member", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update member enrollment"})
	default:
		writeJSON(w, http.StatusOK, updated)
	}
}

func (h *Handler) ListRelationshipTypes(w http.ResponseWriter, r *http.Request) {
	items, err := h.policyMembers.ListRelationshipTypes(r.Context())
	if err != nil {
		slog.Error("list relationship types", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list relationship types"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// requireAccessiblePolicyMember writes 404 unless the enrolment's member and current package are in scope.
func (h *Handler) requireAccessiblePolicyMember(w http.ResponseWriter, r *http.Request, id int64) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.policyMemberLocator == nil || h.memberAccess == nil || h.policies == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "enrollment access check is unavailable"})
		return false
	}
	notFound := func() bool {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": repository.ErrPolicyMemberNotFound.Error()})
		return false
	}
	failed := func(err error) bool {
		slog.Error("check policy member access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify enrollment access"})
		return false
	}
	memberID, policyID, err := h.policyMemberLocator.Locate(r.Context(), id)
	if errors.Is(err, repository.ErrPolicyMemberNotFound) {
		return notFound()
	}
	if err != nil {
		return failed(err)
	}
	allowed, err := h.memberAccess.CanAccessMember(r.Context(), principal.UserID, memberID, "")
	if err != nil {
		return failed(err)
	}
	if !allowed {
		return notFound()
	}
	allowed, err = h.policies.CanEnrollPolicy(r.Context(), principal.UserID, policyID)
	if err != nil {
		return failed(err)
	}
	if !allowed {
		return notFound()
	}
	return true
}

// requireWaiver writes 403 unless the caller holds PREMIUM_WAIVE at the package's scheme unit (Task 60).
func (h *Handler) requireWaiver(w http.ResponseWriter, r *http.Request, policyID int64) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	allowed, err := h.policies.CanEnrollPolicy(model.WithScopePrivileges(r.Context(), []string{"PREMIUM_WAIVE"}), principal.UserID, policyID)
	if err != nil {
		slog.Error("check premium waiver", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify premium waiver"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "waiving a premium requires PREMIUM_WAIVE for this package's scheme"})
		return false
	}
	return true
}
