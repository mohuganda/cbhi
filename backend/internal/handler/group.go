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
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

func (h *Handler) ListGroups(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	groups, err := h.groupLister.List(r.Context(), principal.UserID)
	if err != nil {
		slog.Error("list groups", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list groups"})
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

type updateGroupRequest struct {
	TotalMembers  *int64 `json:"total_members"`
	MaleMembers   *int64 `json:"male_members"`
	FemaleMembers *int64 `json:"female_members"`

	GroupNumber        string  `json:"group_number"`
	GroupName          string  `json:"group_name"`
	GroupType          string  `json:"group_type"`
	RegistrationDate   *string `json:"registration_date"`
	RegistrationNumber *string `json:"registration_number"`
	PhoneNumber        *string `json:"phone_number"`
	Email              *string `json:"email"`
	Status             string  `json:"status"`
	IsCurrent          *bool   `json:"is_current"`
	UpdatedBy          string  `json:"updated_by"`
}

func (h *Handler) UpdateGroup(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "group id must be a positive integer"})
		return
	}
	var request updateGroupRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	var ok bool
	if request.UpdatedBy, ok = actor(w, r); !ok {
		return
	}
	registrationDate, err := parseOptionalDate(request.RegistrationDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "registration_date must use YYYY-MM-DD"})
		return
	}
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	updated, err := h.groupUpdater.Update(r.Context(), principal.UserID, &model.Group{TotalMembers: request.TotalMembers, MaleMembers: request.MaleMembers, FemaleMembers: request.FemaleMembers, ID: id, GroupNumber: request.GroupNumber, GroupName: request.GroupName, RegistrationDate: registrationDate, RegistrationNumber: request.RegistrationNumber, PhoneNumber: request.PhoneNumber, Email: request.Email, Status: request.Status, IsCurrent: boolValue(request.IsCurrent, true), UpdatedBy: &request.UpdatedBy}, request.GroupType)
	if errors.Is(err, service.ErrInvalidGroupRegistration) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if errors.Is(err, repository.ErrGroupNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "group not found"})
		return
	}
	if err != nil {
		slog.Error("update group", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update group"})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

type registerGroupRequest struct {
	TotalMembers  *int64 `json:"total_members"`
	MaleMembers   *int64 `json:"male_members"`
	FemaleMembers *int64 `json:"female_members"`

	GroupNumber        string  `json:"group_number"`
	GroupName          string  `json:"group_name"`
	GroupType          string  `json:"group_type"`
	RegistrationDate   *string `json:"registration_date"`
	RegistrationNumber *string `json:"registration_number"`
	PhoneNumber        *string `json:"phone_number"`
	Email              *string `json:"email"`
	Status             string  `json:"status"`
	CreatedBy          string  `json:"created_by"`
	IsCurrent          *bool   `json:"is_current"`
	Address            struct {
		Country            *string  `json:"country"`
		SubRegion          *string  `json:"sub_region"`
		District           *string  `json:"district"`
		County             *string  `json:"county"`
		SubCounty          *string  `json:"subcounty"`
		Parish             *string  `json:"parish"`
		Village            *string  `json:"village"`
		PlotNumber         *string  `json:"plot_number"`
		PostalAddress      *string  `json:"postal_address"`
		Latitude           *float64 `json:"latitude"`
		Longitude          *float64 `json:"longitude"`
		IsPrimary          *bool    `json:"is_primary"`
		Status             string   `json:"status"`
		EffectiveStartDate string   `json:"effective_start_date"`
		EffectiveEndDate   *string  `json:"effective_end_date"`
	} `json:"address"`
	Members []assignGroupMemberRequest `json:"members"`
}

func (h *Handler) RegisterGroup(w http.ResponseWriter, r *http.Request) {
	var request registerGroupRequest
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

	registrationDate, err := parseOptionalDate(request.RegistrationDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "registration_date must use YYYY-MM-DD"})
		return
	}
	effectiveStart, err := parseTimestamp(request.Address.EffectiveStartDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address.effective_start_date must use RFC3339"})
		return
	}
	effectiveEnd, err := parseOptionalTimestamp(request.Address.EffectiveEndDate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address.effective_end_date must use RFC3339"})
		return
	}
	members := make([]model.GroupMemberAssignment, 0, len(request.Members))
	for _, memberRequest := range request.Members {
		assignment, err := parseGroupMemberAssignment(memberRequest, request.CreatedBy)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		assignment.GroupNumber = request.GroupNumber
		// Attached members must be in the caller's scope, as for POST /group-members.
		if !h.requireAccessibleMember(w, r, assignment.MemberID, assignment.MemberNumber) {
			return
		}
		members = append(members, *assignment)
	}

	registration := &model.GroupRegistration{
		GroupType: request.GroupType,
		Group: model.Group{
			TotalMembers:  request.TotalMembers,
			MaleMembers:   request.MaleMembers,
			FemaleMembers: request.FemaleMembers,

			GroupNumber: request.GroupNumber, GroupName: request.GroupName,
			RegistrationDate: registrationDate, RegistrationNumber: request.RegistrationNumber,
			PhoneNumber: request.PhoneNumber, Email: request.Email, Status: request.Status,
			CreatedBy: request.CreatedBy, IsCurrent: boolValue(request.IsCurrent, true),
		},
		Address: model.GroupAddress{
			Country: request.Address.Country, SubRegion: request.Address.SubRegion,
			District: request.Address.District, County: request.Address.County,
			SubCounty: request.Address.SubCounty, Parish: request.Address.Parish,
			Village: request.Address.Village, PlotNumber: request.Address.PlotNumber,
			PostalAddress: request.Address.PostalAddress, Latitude: request.Address.Latitude,
			Longitude: request.Address.Longitude, IsPrimary: boolValue(request.Address.IsPrimary, true),
			Status: request.Address.Status, EffectiveStartDate: effectiveStart,
			EffectiveEndDate: effectiveEnd,
		},
		Members: members,
	}

	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	registration.CreatorUserID = principal.UserID

	created, err := h.groups.Register(r.Context(), registration)
	if errors.Is(err, repository.ErrNoOrganisationUnit) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	if errors.Is(err, service.ErrInvalidGroupRegistration) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if errors.Is(err, repository.ErrGroupTypeNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "group type not found"})
		return
	}
	if err != nil {
		slog.Error("register group", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to register group"})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// requireAccessibleGroup writes 400 "group not found" for a group outside the caller's hierarchy.
func (h *Handler) requireAccessibleGroup(w http.ResponseWriter, r *http.Request, groupNumber string) bool {
	groupNumber = strings.TrimSpace(groupNumber)
	if groupNumber == "" {
		return true
	}
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.groupAccess == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "group access check is unavailable"})
		return false
	}
	allowed, err := h.groupAccess.CanAccessGroup(r.Context(), principal.UserID, groupNumber)
	if err != nil {
		slog.Error("check group access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify group access"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "group not found"})
		return false
	}
	return true
}
