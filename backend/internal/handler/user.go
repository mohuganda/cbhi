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
	query := listQuery(r)
	users, total, err := h.userLister.List(r.Context(), principal.UserID, query)
	if err != nil {
		slog.Error("list users", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list users"})
		return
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
	writePage(w, users, total, query)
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
	if err := h.roles.AssignPrimary(r.Context(), uuid, request.RoleName, request.AssignedBy); errors.Is(err, repository.ErrUserNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	} else if errors.Is(err, repository.ErrRoleNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role not found"})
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
	if len(request.RoleNames) != 1 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "exactly one role is required"})
		return
	}
	if err := h.roles.AssignPrimary(r.Context(), uuid, request.RoleNames[0], request.AssignedBy); errors.Is(err, repository.ErrUserNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	} else if errors.Is(err, repository.ErrRoleNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "role not found"})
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
	if err != nil {
		slog.Error("update user", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update user"})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) ListPrivileges(w http.ResponseWriter, r *http.Request) {
	if !h.roleManagerReady(w) {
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
	if writeRoleError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"role_id": id, "privilege_codes": codes})
}

// CreateRole adds a role with the privileges it grants; you can only grant privileges your roles grant.
func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	if !h.roleManagerReady(w) {
		return
	}
	var request struct {
		RoleName       string   `json:"role_name"`
		Description    *string  `json:"description"`
		PrivilegeCodes []string `json:"privilege_codes"`
	}
	if !decodeOne(w, r, &request) {
		return
	}
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok || principal.UserID <= 0 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	created, err := h.roleManager.CreateRole(r.Context(), model.Role{RoleName: request.RoleName, Description: request.Description}, privilegeCodes(request.PrivilegeCodes), principal.UserID, principal.Username)
	if writeRoleError(w, err) {
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// DeleteRole removes a role nobody holds.
func (h *Handler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	id, ok := roleID(w, r)
	if !ok || !h.roleManagerReady(w) {
		return
	}
	username, ok := actor(w, r)
	if !ok {
		return
	}
	if writeRoleError(w, h.roleManager.DeleteRole(r.Context(), id, username)) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"is_current": false})
}

// UpdateRole changes a role's name and description.
func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	id, ok := roleID(w, r)
	if !ok || !h.roleManagerReady(w) {
		return
	}
	var request struct {
		RoleName    string  `json:"role_name"`
		Description *string `json:"description"`
	}
	if !decodeOne(w, r, &request) {
		return
	}
	username, ok := actor(w, r)
	if !ok {
		return
	}
	updated, err := h.roleManager.UpdateRole(r.Context(), model.Role{ID: id, RoleName: request.RoleName, Description: request.Description}, username)
	if writeRoleError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// ReplaceRolePrivileges sets every privilege a role grants; you can only add privileges your roles grant.
func (h *Handler) ReplaceRolePrivileges(w http.ResponseWriter, r *http.Request) {
	id, ok := roleID(w, r)
	if !ok || !h.roleManagerReady(w) {
		return
	}
	var request struct {
		PrivilegeCodes []string `json:"privilege_codes"`
	}
	if !decodeOne(w, r, &request) {
		return
	}
	if request.PrivilegeCodes == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "privilege_codes is required"})
		return
	}
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok || principal.UserID <= 0 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	codes := privilegeCodes(request.PrivilegeCodes)
	if writeRoleError(w, h.roleManager.ReplaceRolePrivileges(r.Context(), id, codes, principal.UserID, principal.Username)) {
		return
	}
	sorted := slices.Clone(codes)
	slices.Sort(sorted)
	writeJSON(w, http.StatusOK, map[string]any{"role_id": id, "privilege_codes": sorted})
}

// privilegeCodes upper-cases the codes and drops blanks and repeats.
func privilegeCodes(requested []string) []string {
	codes := make([]string, 0, len(requested))
	for _, code := range requested {
		if code = strings.ToUpper(strings.TrimSpace(code)); code != "" && !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}
	return codes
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

// decodeOne reads exactly one JSON object with no unknown fields.
func decodeOne(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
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
	case errors.Is(err, repository.ErrDuplicateRole), errors.Is(err, repository.ErrSystemRole), errors.As(err, new(repository.RoleInUseError)):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrPrivilegeNotHeld):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrPrivilegeNotFound), errors.Is(err, repository.ErrInvalidRoleName):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		slog.Error("manage role", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save role"})
	}
	return true
}
