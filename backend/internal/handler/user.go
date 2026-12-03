package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type updateUserRequest struct {
	OrganisationUnitID *int64  `json:"organisation_unit_id"`
	Username           string  `json:"username"`
	FirstName          *string `json:"first_name"`
	MiddleName         *string `json:"middle_name"`
	LastName           *string `json:"last_name"`
	Email              string  `json:"email"`
	PhoneNumber        *string `json:"phone_number"`
	Status             string  `json:"status"`
	IsActive           bool    `json:"is_active"`
	MemberID           *int64  `json:"member_id"`
	LocationID         *int64  `json:"location_id"`
	Gender             *string `json:"gender"`
	UpdatedBy          string  `json:"updated_by"`
}

type assignUserRoleRequest struct {
	RoleName   string `json:"role_name"`
	AssignedBy string `json:"assigned_by"`
}

type replaceUserRolesRequest struct {
	RoleNames  []string `json:"role_names"`
	AssignedBy string   `json:"assigned_by"`
}

type createUserRequest struct {
	OrganisationUnitID int64   `json:"organisation_unit_id"`
	Username           string  `json:"username"`
	Password           string  `json:"password"`
	FirstName          *string `json:"first_name"`
	MiddleName         *string `json:"middle_name"`
	LastName           *string `json:"last_name"`
	Email              string  `json:"email"`
	PhoneNumber        *string `json:"phone_number"`
	Status             string  `json:"status"`
	IsActive           *bool   `json:"is_active"`
	MemberID           *int64  `json:"member_id"`
	LocationID         *int64  `json:"location_id"`
	Gender             *string `json:"gender"`
	CreatedBy          string  `json:"created_by"`
	RoleName           string  `json:"role_name"`
	OrganizationID     *int64  `json:"organization_id"`
	IsPrimary          *bool   `json:"is_primary"`
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	if h.userScope == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "user access check is unavailable"})
		return
	}
	all, err := h.userLister.List(r.Context())
	if err != nil {
		slog.Error("list users", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list users"})
		return
	}
	// Only users inside the administrator's organisation scope are listed.
	manageable, err := h.userScope.ManageableUserIDs(r.Context(), principal.UserID)
	if err != nil {
		slog.Error("list manageable users", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list users"})
		return
	}
	users := make([]model.User, 0, len(all))
	for _, user := range all {
		if manageable[user.ID] {
			users = append(users, user)
		}
	}
	rolesByUser, err := h.roles.ListActiveByUser(r.Context())
	if err != nil {
		slog.Error("list user roles", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list user roles"})
		return
	}
	for index := range users {
		users[index].Roles = rolesByUser[users[index].ID]
		if users[index].Roles == nil {
			users[index].Roles = []string{}
		}
	}
	writeJSON(w, http.StatusOK, users)
}

func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.roles.List(r.Context())
	if err != nil {
		slog.Error("list roles", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list roles"})
		return
	}
	writeJSON(w, http.StatusOK, roles)
}

func (h *Handler) AssignUserRole(w http.ResponseWriter, r *http.Request) {
	var uuid pgtype.UUID
	if err := uuid.Scan(r.PathValue("uuid")); err != nil || !uuid.Valid {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid user UUID"})
		return
	}
	var request assignUserRoleRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	var ok bool
	if request.AssignedBy, ok = actor(w, r); !ok {
		return
	}
	if request.RoleName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role_name is required"})
		return
	}
	if rejectSelf(w, r, uuid, "you cannot change your own roles") {
		return
	}
	if !h.requireManageableUser(w, r, uuid) {
		return
	}
	if err := h.roles.AssignPrimary(r.Context(), uuid, request.RoleName, request.AssignedBy); errors.Is(err, repository.ErrUserNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	} else if errors.Is(err, repository.ErrRoleNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role not found"})
		return
	} else if errors.Is(err, repository.ErrLastAdministrator) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	} else if err != nil {
		slog.Error("assign user role", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to assign role"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"role_name": request.RoleName})
}

func (h *Handler) ReplaceUserRoles(w http.ResponseWriter, r *http.Request) {
	var uuid pgtype.UUID
	if err := uuid.Scan(r.PathValue("uuid")); err != nil || !uuid.Valid {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid user UUID"})
		return
	}
	var request replaceUserRolesRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	var ok bool
	if request.AssignedBy, ok = actor(w, r); !ok {
		return
	}
	if len(request.RoleNames) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "at least one role is required"})
		return
	}
	if rejectSelf(w, r, uuid, "you cannot change your own roles") {
		return
	}
	if !h.requireManageableUser(w, r, uuid) {
		return
	}
	if err := h.roles.ReplaceActive(r.Context(), uuid, request.RoleNames, request.AssignedBy); errors.Is(err, repository.ErrUserNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	} else if errors.Is(err, repository.ErrRoleNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "one or more roles were not found"})
		return
	} else if errors.Is(err, repository.ErrLastAdministrator) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	} else if err != nil {
		slog.Error("replace user roles", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update roles"})
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"roles": request.RoleNames})
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var request createUserRequest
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

	if request.OrganisationUnitID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "organisation_unit_id is required"})
		return
	}
	principal, authenticated := middleware.PrincipalFromContext(r.Context())
	if !authenticated {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	allowed, err := h.organisationAccess.CanAccessUnit(r.Context(), principal.UserID, request.OrganisationUnitID)
	if err != nil {
		slog.Error("check organisation access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check organisation access"})
		return
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "organisation is outside your access scope"})
		return
	}
	request.CreatedBy = principal.Username
	isActive := true
	if request.IsActive != nil {
		isActive = *request.IsActive
	}

	user := &model.User{
		OrganisationUnitID: request.OrganisationUnitID,
		Username:           request.Username,
		FirstName:          request.FirstName,
		MiddleName:         request.MiddleName,
		LastName:           request.LastName,
		Email:              request.Email,
		PhoneNumber:        request.PhoneNumber,
		Status:             request.Status,
		IsActive:           isActive,
		MemberID:           request.MemberID,
		LocationID:         request.LocationID,
		Gender:             request.Gender,
		CreatedBy:          request.CreatedBy,
	}
	isPrimary := true
	if request.IsPrimary != nil {
		isPrimary = *request.IsPrimary
	}

	created, err := h.users.Create(r.Context(), user, request.Password, model.UserRole{
		RoleName:       request.RoleName,
		OrganizationID: request.OrganizationID,
		IsPrimary:      isPrimary,
	})
	if errors.Is(err, service.ErrInvalidUser) {
		writeValidationError(w, err)
		return
	}
	if errors.Is(err, repository.ErrDuplicateEmail) {
		writeFieldError(w, http.StatusConflict, "email", repository.ErrDuplicateEmail.Error())
		return
	}
	if errors.Is(err, repository.ErrOrganisationUnitNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "active organisation unit not found"})
		return
	}
	if errors.Is(err, repository.ErrRoleNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role not found"})
		return
	}
	if err != nil {
		slog.Error("create user", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create user"})
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	var uuid pgtype.UUID
	if err := uuid.Scan(r.PathValue("uuid")); err != nil || !uuid.Valid {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid user UUID"})
		return
	}
	var request updateUserRequest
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
	updatedBy, ok := actor(w, r)
	if !ok {
		return
	}
	if deactivates(request.Status, request.IsActive) && rejectSelf(w, r, uuid, "you cannot deactivate your own account") {
		return
	}
	// The target user must be in scope.
	if !h.requireManageableUser(w, r, uuid) {
		return
	}
	var unitID int64
	if request.OrganisationUnitID != nil {
		if *request.OrganisationUnitID <= 0 {
			writeJSON(w, 400, map[string]string{"error": "organisation_unit_id must be greater than zero"})
			return
		}
		principal, ok := middleware.PrincipalFromContext(r.Context())
		if !ok {
			writeJSON(w, 401, map[string]string{"error": "authentication is required"})
			return
		}
		allowed, err := h.organisationAccess.CanAccessUnit(r.Context(), principal.UserID, *request.OrganisationUnitID)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "failed to check organisation access"})
			return
		}
		if !allowed {
			writeJSON(w, 403, map[string]string{"error": "organisation is outside your access scope"})
			return
		}
		unitID = *request.OrganisationUnitID
		updatedBy = principal.Username
	}
	updated, err := h.userUpdater.Update(r.Context(), &model.User{OrganisationUnitID: unitID, UUID: uuid, Username: request.Username, FirstName: request.FirstName, MiddleName: request.MiddleName, LastName: request.LastName, Email: request.Email, PhoneNumber: request.PhoneNumber, Status: request.Status, IsActive: request.IsActive, MemberID: request.MemberID, LocationID: request.LocationID, Gender: request.Gender, CreatedBy: updatedBy, UpdatedBy: &updatedBy})
	if errors.Is(err, repository.ErrOrganisationUnitNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "active organisation unit not found"})
		return
	}
	if errors.Is(err, service.ErrInvalidUser) {
		writeValidationError(w, err)
		return
	}
	if errors.Is(err, repository.ErrDuplicateEmail) {
		writeFieldError(w, http.StatusConflict, "email", repository.ErrDuplicateEmail.Error())
		return
	}
	if errors.Is(err, repository.ErrUserNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if errors.Is(err, repository.ErrLastAdministrator) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		slog.Error("update user", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update user"})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// requireManageableUser writes 404 for a user outside the administrator's scope.
func (h *Handler) requireManageableUser(w http.ResponseWriter, r *http.Request, uuid pgtype.UUID) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.userScope == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "user access check is unavailable"})
		return false
	}
	allowed, err := h.userScope.CanManageUser(r.Context(), principal.UserID, uuid)
	if err != nil {
		slog.Error("check user management access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify user access"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return false
	}
	return true
}

// isSelf reports whether the target user is the authenticated user.
func isSelf(r *http.Request, target pgtype.UUID) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		return false
	}
	var own pgtype.UUID
	if err := own.Scan(principal.UserUUID); err != nil || !own.Valid {
		return false
	}
	return own.Bytes == target.Bytes
}

// rejectSelf writes 403 when the target user is the authenticated user.
func rejectSelf(w http.ResponseWriter, r *http.Request, target pgtype.UUID, message string) bool {
	if !isSelf(r, target) {
		return false
	}
	writeJSON(w, http.StatusForbidden, map[string]string{"error": message})
	return true
}

// deactivates reports whether an update leaves the account inactive.
func deactivates(status string, isActive bool) bool {
	status = strings.TrimSpace(status)
	return !isActive || (status != "" && !strings.EqualFold(status, "active"))
}
