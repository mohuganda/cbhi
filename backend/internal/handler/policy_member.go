package handler

import (
	"encoding/json"
	"errors"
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
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return
	}
	request.Status = strings.TrimSpace(request.Status)
	request.CreatedBy = strings.TrimSpace(request.CreatedBy)
	if request.MemberID <= 0 || request.PolicyID <= 0 || request.Status == "" || request.CreatedBy == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member_id, policy_id, status and created_by are required"})
		return
	}
	var validStatus bool
	if request.Status, validStatus = normaliseEnrolmentStatus(request.Status); !validStatus {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": enrolmentStatusError})
		return
	}
	if boolValue(request.IsPrincipal, false) {
		request.RelationshipType = nil
		request.PrincipalPolicyMemberID = nil
	} else if request.RelationshipType == nil || request.PrincipalPolicyMemberID == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "principal_policy_member_id and relationship_type are required for a non-principal member"})
		return
	}
	// Enrolments start today; any effective_date in the request is ignored.
	effectiveDate := enrolmentStartDate()
	expiryDate, err := parseOptionalDate(request.ExpiryDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expiry_date must use YYYY-MM-DD"})
		return
	}
	if expiryDate != nil && expiryDate.Before(effectiveDate) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expiry_date cannot precede the enrolment start date (today)"})
		return
	}
	if !h.requireEnrollmentPolicy(w, r, request.PolicyID) {
		return
	}
	if boolValue(request.IsPrincipal, false) {
		if err := request.Payment.Validate(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	} else if request.Payment != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dependants are covered by the principal member's premium"})
		return
	}
	principal, _ := middleware.PrincipalFromContext(r.Context())
	request.CreatedBy = principal.Username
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
	if writeEnrolmentMemberError(w, err) || writePrincipalCoverError(w, err) {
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
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	request.Status = strings.TrimSpace(request.Status)
	request.UpdatedBy = strings.TrimSpace(request.UpdatedBy)
	if request.PolicyID <= 0 || request.Status == "" || request.UpdatedBy == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy_id, status and updated_by are required"})
		return
	}
	var validStatus bool
	if request.Status, validStatus = normaliseEnrolmentStatus(request.Status); !validStatus {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": enrolmentStatusError})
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
	// The start date cannot change; the repository checks expiry against it.
	expiryDate, err := parseOptionalDate(request.ExpiryDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expiry_date must use YYYY-MM-DD"})
		return
	}
	if !h.requireEnrollmentPolicy(w, r, request.PolicyID) {
		return
	}
	updated, err := h.policyMembers.Update(r.Context(), &model.PolicyMember{ID: id, RelationshipType: request.RelationshipType, PrincipalPolicyMemberID: request.PrincipalPolicyMemberID, IsPrincipal: isPrincipal, ExpiryDate: expiryDate, Status: request.Status, PolicyID: request.PolicyID}, request.UpdatedBy)
	if writeEnrolmentMemberError(w, err) || writePrincipalCoverError(w, err) {
		return
	}
	switch {
	case errors.Is(err, repository.ErrPolicyMemberAlreadyExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrInvalidPrincipalPolicyMember), errors.Is(err, repository.ErrExpiryBeforeEnrolmentStart):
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

// writeEnrolmentMemberError writes 404 for a non-current member, 422 for a deceased or inactive one.
func writeEnrolmentMemberError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, repository.ErrMemberNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "member not found"})
	case errors.Is(err, repository.ErrEnrolmentMemberDeceased), errors.Is(err, repository.ErrEnrolmentMemberInactive):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
	default:
		return false
	}
	return true
}

// writePrincipalCoverError writes 422 for an inactive or expired principal, 400 for dates outside its cover.
func writePrincipalCoverError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, repository.ErrPrincipalCoverInactive), errors.Is(err, repository.ErrPrincipalCoverExpired):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrDependantOutsidePrincipalCover):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		return false
	}
	return true
}

var eastAfricaTime = time.FixedZone("EAT", 3*60*60)

// enrolmentStartDate is today in Uganda (EAT); client effective dates are ignored.
func enrolmentStartDate() time.Time {
	year, month, day := time.Now().In(eastAfricaTime).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

var enrolmentStatuses = map[string]bool{"active": true, "inactive": true, "suspended": true}

const enrolmentStatusError = "status must be active, inactive or suspended"

// normaliseEnrolmentStatus lower-cases status and reports whether it is allowed.
func normaliseEnrolmentStatus(status string) (string, bool) {
	status = strings.ToLower(strings.TrimSpace(status))
	return status, enrolmentStatuses[status]
}
