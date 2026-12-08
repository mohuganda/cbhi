package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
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
	RoleName           string `json:"role_name"`
	OrganisationUnitID *int64 `json:"organisation_unit_id"`
	AssignedBy         string `json:"assigned_by"`
}

type replaceUserRolesRequest struct {
	// Roles pairs each role with a unit; RoleNames assigns roles at the user's primary unit.
	Roles      []model.RoleAssignment `json:"roles"`
	RoleNames  []string               `json:"role_names"`
	AssignedBy string                 `json:"assigned_by"`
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
	inScope, err := h.userScope.AccessibleUserIDs(r.Context(), principal.UserID)
	if err != nil {
		slog.Error("list accessible users", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list users"})
		return
	}
	users := make([]model.User, 0, len(all))
	for _, user := range all {
		if inScope[user.ID] {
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
		users[index].Roles = []string{}
		users[index].RoleAssignments = rolesByUser[users[index].ID]
		if users[index].RoleAssignments == nil {
			users[index].RoleAssignments = []model.RoleAssignment{}
		}
		for _, assignment := range users[index].RoleAssignments {
			if !slices.Contains(users[index].Roles, assignment.RoleName) {
				users[index].Roles = append(users[index].Roles, assignment.RoleName)
			}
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
		writeBodyError(w, err, "invalid request body")
		return
	}
	var ok bool
	if request.AssignedBy, ok = actor(w, r); !ok {
		return
	}
	if rejectSelf(w, r, uuid, "you cannot change your own roles") {
		return
	}
	if request.RoleName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role_name is required"})
		return
	}
	assignments := []model.RoleAssignment{{RoleName: request.RoleName, OrganisationUnitID: request.OrganisationUnitID}}
	if !h.requireManageableUser(w, r, uuid) || !h.resolveRoleUnits(w, r, uuid, assignments) {
		return
	}
	if err := h.roles.AssignPrimary(r.Context(), uuid, assignments[0], request.AssignedBy); errors.Is(err, repository.ErrUserNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	} else if errors.Is(err, repository.ErrRoleInactive) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	} else if errors.Is(err, repository.ErrRoleNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role not found"})
		return
	} else if errors.Is(err, repository.ErrRoleLevel) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": roleLevelMessage(err)})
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
		writeBodyError(w, err, "invalid request body")
		return
	}
	var ok bool
	if request.AssignedBy, ok = actor(w, r); !ok {
		return
	}
	if rejectSelf(w, r, uuid, "you cannot change your own roles") {
		return
	}
	assignments := request.Roles
	for _, name := range request.RoleNames {
		assignments = append(assignments, model.RoleAssignment{RoleName: name})
	}
	if len(assignments) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "at least one role is required"})
		return
	}
	if !h.requireManageableUser(w, r, uuid) || !h.resolveRoleUnits(w, r, uuid, assignments) {
		return
	}
	if err := h.roles.ReplaceActive(r.Context(), uuid, assignments, request.AssignedBy); errors.Is(err, repository.ErrUserNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	} else if errors.Is(err, repository.ErrRoleInactive) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	} else if errors.Is(err, repository.ErrRoleNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "one or more roles were not found"})
		return
	} else if errors.Is(err, repository.ErrRoleLevel) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": roleLevelMessage(err)})
		return
	} else if errors.Is(err, repository.ErrLastAdministrator) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	} else if err != nil {
		slog.Error("replace user roles", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update roles"})
		return
	}
	writeJSON(w, http.StatusOK, map[string][]model.RoleAssignment{"roles": assignments})
}

// resolveRoleUnits fills missing units with the user's primary unit and requires each unit in the caller's scope.
func (h *Handler) resolveRoleUnits(w http.ResponseWriter, r *http.Request, uuid pgtype.UUID, assignments []model.RoleAssignment) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.organisationAccess == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "organisation access check is unavailable"})
		return false
	}
	for index := range assignments {
		if strings.TrimSpace(assignments[index].RoleName) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role_name is required"})
			return false
		}
		if assignments[index].OrganisationUnitID == nil {
			unit, err := h.roles.PrimaryUnit(r.Context(), uuid)
			if errors.Is(err, repository.ErrUserNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
				return false
			} else if err != nil {
				slog.Error("find primary unit", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update roles"})
				return false
			} else if unit == nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "organisation_unit_id is required: the user has no organisation unit"})
				return false
			}
			assignments[index].OrganisationUnitID = unit
		}
		allowed, err := h.organisationAccess.CanAccessUnit(r.Context(), principal.UserID, *assignments[index].OrganisationUnitID)
		if err != nil {
			slog.Error("check organisation access", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check organisation access"})
			return false
		}
		if !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "organisation is outside your access scope"})
			return false
		}
		if !h.requireGrantableRole(w, r, principal.UserID, assignments[index].RoleName, *assignments[index].OrganisationUnitID) {
			return false
		}
	}
	return true
}

// requireGrantableRole enforces Task 46: only roles whose privileges the caller already holds at that unit.
func (h *Handler) requireGrantableRole(w http.ResponseWriter, r *http.Request, actorID int64, roleName string, unitID int64) bool {
	if h.grants == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "role grant check is unavailable"})
		return false
	}
	allowed, err := h.grants.CanGrantRole(r.Context(), actorID, roleName, unitID)
	if err != nil {
		slog.Error("check role grant", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check role grant"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "you can only grant roles whose privileges you hold at that organisation"})
		return false
	}
	return true
}

// requireManageableUser hides users outside the administrator's units (404) and refuses users who hold
// privileges the administrator doesn't, such as a national administrator (403).
func (h *Handler) requireManageableUser(w http.ResponseWriter, r *http.Request, target pgtype.UUID) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if h.grants == nil || h.userScope == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "user access check is unavailable"})
		return false
	}
	inScope, err := h.userScope.CanAccessUser(r.Context(), principal.UserID, target)
	if err != nil {
		slog.Error("check user access", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify user access"})
		return false
	}
	if !inScope {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return false
	}
	allowed, err := h.grants.CanManageUser(r.Context(), principal.UserID, target)
	if err != nil {
		slog.Error("check user management", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check user management"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "you cannot change a user who holds privileges you don't"})
		return false
	}
	return true
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var request createUserRequest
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
	if request.RoleName != "" && !h.requireGrantableRole(w, r, principal.UserID, request.RoleName, request.OrganisationUnitID) {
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
	if errors.Is(err, repository.ErrRoleInactive) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if errors.Is(err, repository.ErrRoleNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role not found"})
		return
	}
	if errors.Is(err, repository.ErrRoleLevel) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": roleLevelMessage(err)})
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
		writeBodyError(w, err, "invalid request body")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeBodyError(w, err, "request body must contain one JSON object")
		return
	}
	updatedBy, ok := actor(w, r)
	if !ok {
		return
	}
	if deactivates(request.Status, request.IsActive) && rejectSelf(w, r, uuid, "you cannot deactivate your own account") {
		return
	}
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

// roleLevelMessage drops wrapping such as "create user: " from a role level error.
func roleLevelMessage(err error) string {
	message := err.Error()
	if index := strings.Index(message, repository.ErrRoleLevel.Error()); index >= 0 {
		return message[index:]
	}
	return message
}

type roleRequest struct {
	RoleCode    string  `json:"role_code"`
	RoleName    string  `json:"role_name"`
	Description *string `json:"description"`
	MinLevel    int     `json:"min_level"`
	MaxLevel    int     `json:"max_level"`
}

func (h *Handler) ListPrivileges(w http.ResponseWriter, r *http.Request) {
	if h.roleManager == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "role management is unavailable"})
		return
	}
	items, err := h.roleManager.ListPrivileges(r.Context())
	if err != nil {
		slog.Error("list privileges", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list privileges"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) GetRolePrivileges(w http.ResponseWriter, r *http.Request) {
	id, ok := roleID(w, r)
	if !ok || !h.roleManagerReady(w) {
		return
	}
	codes, err := h.roleManager.RolePrivileges(r.Context(), id)
	if errors.Is(err, repository.ErrRoleNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "role not found"})
		return
	}
	if err != nil {
		slog.Error("list role privileges", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list role privileges"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"role_id": id, "privilege_codes": codes})
}

func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	var request roleRequest
	if !decodeOne(w, r, &request) || !h.requireNational(w, r, "ROLE_CREATE") {
		return
	}
	principal, _ := middleware.PrincipalFromContext(r.Context())
	created, err := h.roleManager.CreateRole(r.Context(), model.Role{RoleCode: request.RoleCode, RoleName: request.RoleName, Description: request.Description, MinLevel: request.MinLevel, MaxLevel: request.MaxLevel}, principal.Username)
	if writeRoleError(w, err) {
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	id, ok := roleID(w, r)
	if !ok {
		return
	}
	var request roleRequest
	if !decodeOne(w, r, &request) || !h.requireNational(w, r, "ROLE_UPDATE") {
		return
	}
	principal, _ := middleware.PrincipalFromContext(r.Context())
	updated, err := h.roleManager.UpdateRole(r.Context(), model.Role{ID: id, RoleName: request.RoleName, Description: request.Description, MinLevel: request.MinLevel, MaxLevel: request.MaxLevel}, principal.Username)
	if writeRoleError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// SetRoleStatus switches a role on or off. Like other role changes it needs ROLE_UPDATE at the national unit.
func (h *Handler) SetRoleStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := roleID(w, r)
	if !ok {
		return
	}
	var request struct {
		Status string `json:"status"`
	}
	if !decodeOne(w, r, &request) || !h.requireNational(w, r, "ROLE_UPDATE") {
		return
	}
	principal, _ := middleware.PrincipalFromContext(r.Context())
	updated, err := h.roleManager.SetRoleStatus(r.Context(), id, strings.ToUpper(strings.TrimSpace(request.Status)), principal.Username)
	if writeRoleError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) ReplaceRolePrivileges(w http.ResponseWriter, r *http.Request) {
	id, ok := roleID(w, r)
	if !ok {
		return
	}
	var request struct {
		PrivilegeCodes []string `json:"privilege_codes"`
	}
	if !decodeOne(w, r, &request) || !h.requireNational(w, r, "PRIVILEGE_ASSIGN") {
		return
	}
	if request.PrivilegeCodes == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "privilege_codes is required"})
		return
	}
	principal, _ := middleware.PrincipalFromContext(r.Context())
	if writeRoleError(w, h.roleManager.ReplaceRolePrivileges(r.Context(), id, request.PrivilegeCodes, principal.UserID, principal.Username)) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"role_id": id, "privilege_codes": request.PrivilegeCodes})
}

func roleID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role id must be a positive integer"})
		return 0, false
	}
	return id, true
}

func (h *Handler) roleManagerReady(w http.ResponseWriter) bool {
	if h.roleManager == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "role management is unavailable"})
		return false
	}
	return true
}

// requireNational limits role changes to holders of the privilege at the national unit, since a role applies everywhere.
func (h *Handler) requireNational(w http.ResponseWriter, r *http.Request, code string) bool {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return false
	}
	if !h.roleManagerReady(w) {
		return false
	}
	held, err := h.roleManager.HoldsNationally(r.Context(), principal.UserID, code)
	if err != nil {
		slog.Error("check national privilege", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify privilege"})
		return false
	}
	if !held {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "roles can only be changed by holders of " + code + " at the national level"})
		return false
	}
	return true
}

// decodeOne reads exactly one JSON object with no unknown fields.
func decodeOne(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeBodyError(w, err, "invalid request body")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return false
	}
	return true
}

func writeRoleError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, repository.ErrRoleNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "role not found"})
	case errors.Is(err, repository.ErrDuplicateRole):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrLastAdministrator):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrPrivilegeNotHeld):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrPrivilegeNotFound), errors.Is(err, repository.ErrInvalidRoleLevels), errors.Is(err, repository.ErrInvalidRoleCode), errors.Is(err, repository.ErrInvalidRoleStatus), strings.Contains(err.Error(), "role_name is required"):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		slog.Error("manage role", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save role"})
	}
	return true
}
