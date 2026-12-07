package model

// Role is a selectable system access role.
type Role struct {
	ID       int64  `json:"id"`
	RoleName string `json:"role_name"`
}

// Role codes identify the two system roles in authorization checks.
const (
	// RoleSchemeAdministrator grants access to scheme configuration and user management.
	RoleSchemeAdministrator = "SCHEME_ADMINISTRATOR"
	// RoleSchemeUser grants access to scheme operations.
	RoleSchemeUser = "SCHEME_USER"
)
