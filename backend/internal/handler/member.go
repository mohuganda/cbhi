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
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type memberRelationshipRequest struct {
	RelatedMemberNumber  string  `json:"related_member_number"`
	RelationshipTypeCode string  `json:"relationship_type_code"`
	IsDependent          *bool   `json:"is_dependent"`
	EffectiveFrom        string  `json:"effective_from"`
	EffectiveTo          *string `json:"effective_to"`
	Status               string  `json:"status"`
	IsCurrent            *bool   `json:"is_current"`
}

type registerMemberRequest struct {
	Number               string  `json:"number"`
	NationalIDNumber     *string `json:"national_id_number"`
	FirstName            string  `json:"first_name"`
	LastName             string  `json:"last_name"`
	Gender               *string `json:"gender"`
	Nationality          *string `json:"nationality"`
	DateOfBirth          string  `json:"date_of_birth"`
	Deceased             *bool   `json:"deceased"`
	DateOfDeath          *string `json:"date_of_death"`
	PrimaryPhoneNumber   *string `json:"primary_phone_number"`
	AlternatePhoneNumber *string `json:"alternate_phone_number"`
	Email                *string `json:"email"`
	Occupation           *string `json:"occupation"`
	LevelOfEducation     *string `json:"level_of_education"`
	PhotoURL             *string `json:"photo_url"`
	BiometricID          *string `json:"biometric_id"`
	Status               string  `json:"status"`
	IsCurrent            *bool   `json:"is_current"`
	CreatedBy            string  `json:"created_by"`
	Address              struct {
		Country            *string  `json:"country"`
		SubRegion          *string  `json:"sub_region"`
		District           *string  `json:"district"`
		County             *string  `json:"county"`
		SubCounty          *string  `json:"subcounty"`
		Parish             *string  `json:"parish"`
		Village            *string  `json:"village"`
		AddressTypeCode    string   `json:"address_type_code"`
		PlotNumber         *string  `json:"plot_number"`
		PostalAddress      *string  `json:"postal_address"`
		Latitude           *float64 `json:"latitude"`
		Longitude          *float64 `json:"longitude"`
		IsPrimary          *bool    `json:"is_primary"`
		Status             string   `json:"status"`
		EffectiveStartDate string   `json:"effective_start_date"`
		EffectiveEndDate   *string  `json:"effective_end_date"`
	} `json:"address"`
	Relationship     *memberRelationshipRequest `json:"relationship"`
	GroupAssignment  *assignGroupMemberRequest  `json:"group_assignment"`
	PolicyEnrollment *enrollPolicyMemberRequest `json:"policy_enrollment"`
}

type updateMemberRequest struct {
	Number               string                `json:"number"`
	NationalIDNumber     *string               `json:"national_id_number"`
	FirstName            string                `json:"first_name"`
	LastName             string                `json:"last_name"`
	Gender               *string               `json:"gender"`
	Nationality          *string               `json:"nationality"`
	DateOfBirth          string                `json:"date_of_birth"`
	Deceased             *bool                 `json:"deceased"`
	DateOfDeath          *string               `json:"date_of_death"`
	PrimaryPhoneNumber   *string               `json:"primary_phone_number"`
	AlternatePhoneNumber *string               `json:"alternate_phone_number"`
	Email                *string               `json:"email"`
	Occupation           *string               `json:"occupation"`
	LevelOfEducation     *string               `json:"level_of_education"`
	PhotoURL             *string               `json:"photo_url"`
	BiometricID          *string               `json:"biometric_id"`
	Status               string                `json:"status"`
	IsCurrent            *bool                 `json:"is_current"`
	UpdatedBy            string                `json:"updated_by"`
	Address              *memberAddressDetails `json:"address"`
	GroupAssignment      *memberGroupDetails   `json:"group_assignment"`
}

func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member id must be a positive integer"})
		return
	}
	var request updateMemberRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	// Check the target group before changing anything, so an out-of-scope
	// group cannot leave the member half-updated.
	if request.GroupAssignment != nil && !h.requireAccessibleGroup(w, r, request.GroupAssignment.GroupNumber) {
		return
	}
	dateOfBirth, err := parseDate(request.DateOfBirth)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "date_of_birth must use YYYY-MM-DD"})
		return
	}
	dateOfDeath, err := parseOptionalDate(request.DateOfDeath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "date_of_death must use YYYY-MM-DD"})
		return
	}
	updatedBy, ok := actor(w, r)
	if !ok {
		return
	}
	updated, err := h.memberUpdater.Update(r.Context(), &model.Member{
		ID: id, Number: request.Number, NationalIDNumber: request.NationalIDNumber,
		FirstName: request.FirstName, LastName: request.LastName, Gender: request.Gender, Nationality: request.Nationality,
		DateOfBirth: dateOfBirth, Deceased: boolValue(request.Deceased, false), DateOfDeath: dateOfDeath,
		PrimaryPhoneNumber: request.PrimaryPhoneNumber, AlternatePhoneNumber: request.AlternatePhoneNumber,
		Email: request.Email, Occupation: request.Occupation, LevelOfEducation: request.LevelOfEducation,
		PhotoURL: request.PhotoURL, BiometricID: request.BiometricID, Status: request.Status,
		IsCurrent: boolValue(request.IsCurrent, true), UpdatedBy: &updatedBy,
	})
	if errors.Is(err, service.ErrInvalidMemberRegistration) {
		writeValidationError(w, err)
		return
	}
	if errors.Is(err, repository.ErrDuplicateNationalID) {
		writeFieldError(w, http.StatusConflict, "national_id_number", repository.ErrDuplicateNationalID.Error())
		return
	}
	if errors.Is(err, repository.ErrMemberNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "member not found"})
		return
	}
	if err != nil {
		slog.Error("update member", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update member"})
		return
	}
	if h.db != nil && (request.Address != nil || request.GroupAssignment != nil) {
		if err := h.updateMemberRegistrationDetails(r, id, request.Address, request.GroupAssignment, updatedBy); err != nil {
			slog.Error("update member registration details", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "member updated, but registration details could not be updated"})
			return
		}
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) ListMemberDependants(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member id must be a positive integer"})
		return
	}
	dependants, err := h.dependants.ListDependants(r.Context(), id)
	if err != nil {
		slog.Error("list member dependants", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list member dependants"})
		return
	}
	writeJSON(w, http.StatusOK, dependants)
}

func (h *Handler) RegisterMember(w http.ResponseWriter, r *http.Request) {
	var request registerMemberRequest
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
	var ok bool
	if request.CreatedBy, ok = actor(w, r); !ok {
		return
	}

	dateOfBirth, err := parseDate(request.DateOfBirth)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "date_of_birth must use YYYY-MM-DD"})
		return
	}
	dateOfDeath, err := parseOptionalDate(request.DateOfDeath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "date_of_death must use YYYY-MM-DD"})
		return
	}
	effectiveStart, err := parseTimestamp(request.Address.EffectiveStartDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address.effective_start_date must use RFC3339"})
		return
	}
	addressEnd, err := parseOptionalTimestamp(request.Address.EffectiveEndDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address.effective_end_date must use RFC3339"})
		return
	}
	var relationship *model.MemberRelationship
	if request.Relationship != nil {
		effectiveFrom, err := parseTimestamp(request.Relationship.EffectiveFrom)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "relationship.effective_from must use RFC3339"})
			return
		}
		relationshipEnd, err := parseOptionalTimestamp(request.Relationship.EffectiveTo)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "relationship.effective_to must use RFC3339"})
			return
		}
		relationship = &model.MemberRelationship{
			RelatedMemberNumber:  request.Relationship.RelatedMemberNumber,
			RelationshipTypeCode: request.Relationship.RelationshipTypeCode,
			IsDependent:          boolValue(request.Relationship.IsDependent, false),
			EffectiveFrom:        effectiveFrom, EffectiveTo: relationshipEnd,
			Status:    request.Relationship.Status,
			IsCurrent: boolValue(request.Relationship.IsCurrent, true),
		}
	}
	var groupAssignment *model.GroupMemberAssignment
	if request.GroupAssignment != nil {
		groupAssignment, err = parseGroupMemberAssignment(*request.GroupAssignment, request.CreatedBy)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if !h.requireAccessibleGroup(w, r, groupAssignment.GroupNumber) {
			return
		}
		groupAssignment.MemberNumber = request.Number
	}
	var policyEnrollment *model.PolicyMember
	if request.PolicyEnrollment != nil {
		enrollment := request.PolicyEnrollment
		if enrollment.PolicyID <= 0 || strings.TrimSpace(enrollment.Status) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy_enrollment.policy_id and status are required"})
			return
		}
		isPrincipal := boolValue(enrollment.IsPrincipal, false)
		if isPrincipal {
			enrollment.RelationshipType = nil
			enrollment.PrincipalPolicyMemberID = nil
		} else if enrollment.RelationshipType == nil || enrollment.PrincipalPolicyMemberID == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy_enrollment principal and relationship type are required for a dependant"})
			return
		}
		effectiveDate, parseErr := parseDate(enrollment.EffectiveDate)
		if parseErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy_enrollment.effective_date must use YYYY-MM-DD"})
			return
		}
		expiryDate, parseErr := parseOptionalDate(enrollment.ExpiryDate)
		if parseErr != nil || (expiryDate != nil && expiryDate.Before(effectiveDate)) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy_enrollment.expiry_date must use YYYY-MM-DD and not precede effective_date"})
			return
		}
		if !h.requireEnrollmentPolicy(w, r, enrollment.PolicyID) {
			return
		}
		if isPrincipal {
			if err := enrollment.Payment.Validate(); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
		} else if enrollment.Payment != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dependants are covered by the principal member's premium"})
			return
		}
		policyEnrollment = &model.PolicyMember{Payment: enrollment.Payment, RelationshipType: enrollment.RelationshipType, PrincipalPolicyMemberID: enrollment.PrincipalPolicyMemberID, IsPrincipal: isPrincipal, EffectiveDate: effectiveDate, ExpiryDate: expiryDate, Status: strings.TrimSpace(enrollment.Status), PolicyID: enrollment.PolicyID, CreatedBy: request.CreatedBy}
	}

	registration := &model.MemberRegistration{
		Member: model.Member{
			Number: request.Number, NationalIDNumber: request.NationalIDNumber,
			FirstName: request.FirstName, LastName: request.LastName, Gender: request.Gender, Nationality: request.Nationality,
			DateOfBirth: dateOfBirth, Deceased: boolValue(request.Deceased, false), DateOfDeath: dateOfDeath,
			PrimaryPhoneNumber: request.PrimaryPhoneNumber, AlternatePhoneNumber: request.AlternatePhoneNumber,
			Email: request.Email, Occupation: request.Occupation, LevelOfEducation: request.LevelOfEducation,
			PhotoURL: request.PhotoURL, BiometricID: request.BiometricID, Status: request.Status,
			IsCurrent: boolValue(request.IsCurrent, true), CreatedBy: request.CreatedBy,
		},
		Address: model.MemberAddress{
			Country: request.Address.Country, SubRegion: request.Address.SubRegion,
			District: request.Address.District, County: request.Address.County,
			SubCounty: request.Address.SubCounty, Parish: request.Address.Parish,
			Village: request.Address.Village, AddressTypeCode: request.Address.AddressTypeCode,
			PlotNumber: request.Address.PlotNumber, PostalAddress: request.Address.PostalAddress,
			Latitude: request.Address.Latitude, Longitude: request.Address.Longitude,
			IsPrimary: boolValue(request.Address.IsPrimary, true), Status: request.Address.Status,
			EffectiveStartDate: effectiveStart, EffectiveEndDate: addressEnd,
		},
		Relationship:     relationship,
		GroupAssignment:  groupAssignment,
		PolicyEnrollment: policyEnrollment,
	}

	member, err := h.members.Register(r.Context(), registration)
	if writeEnrollmentPaymentError(w, err) {
		return
	}
	if errors.Is(err, service.ErrInvalidMemberRegistration) {
		writeValidationError(w, err)
		return
	}
	if errors.Is(err, repository.ErrDuplicateNationalID) {
		writeFieldError(w, http.StatusConflict, "national_id_number", repository.ErrDuplicateNationalID.Error())
		return
	}
	if message, ok := memberLookupError(err); ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
		return
	}
	if err != nil {
		slog.Error("register member", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to register member"})
		return
	}
	writeJSON(w, http.StatusCreated, member)
}

func parseDate(value string) (time.Time, error)      { return time.Parse("2006-01-02", value) }
func parseTimestamp(value string) (time.Time, error) { return time.Parse(time.RFC3339, value) }

func parseOptionalDate(value *string) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	parsed, err := parseDate(*value)
	return &parsed, err
}

func parseOptionalTimestamp(value *string) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	parsed, err := parseTimestamp(*value)
	return &parsed, err
}

func boolValue(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func memberLookupError(err error) (string, bool) {
	switch {
	case errors.Is(err, repository.ErrAddressTypeNotFound):
		return "address type not found", true
	case errors.Is(err, repository.ErrRelatedMemberNotFound):
		return "related member not found", true
	case errors.Is(err, repository.ErrRelationshipTypeNotFound):
		return "relationship type not found", true
	case errors.Is(err, repository.ErrInvalidPrincipalPolicyMember):
		return "selected principal is not an active principal member of this package", true
	default:
		return "", false
	}
}

// requireAccessibleMember writes 400 "member not found" for a member outside the caller's scope.
func (h *Handler) requireAccessibleMember(w http.ResponseWriter, r *http.Request, memberID int64, memberNumber string) bool {
	memberNumber = strings.TrimSpace(memberNumber)
	if memberID <= 0 {
		memberID = 0
		if memberNumber == "" {
			return true
		}
	}
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.memberAccess == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "member access check is unavailable"})
		return false
	}
	allowed, err := h.memberAccess.CanAccessMember(r.Context(), principal.UserID, memberID, memberNumber)
	if err != nil {
		slog.Error("check member access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify member access"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member not found"})
		return false
	}
	return true
}
