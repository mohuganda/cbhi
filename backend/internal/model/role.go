package model

// Role is a selectable system access role.
type Role struct {
	ID          int64   `json:"id"`
	RoleCode    string  `json:"role_code"`
	RoleName    string  `json:"role_name"`
	Description *string `json:"description,omitempty"`
	// IsSystem marks Scheme Administrator and Scheme User, which cannot be deleted.
	IsSystem bool `json:"is_system"`
}

// Privilege is a permission that roles grant.
type Privilege struct {
	ID          int64   `json:"id"`
	Code        string  `json:"privilege_code"`
	Name        string  `json:"privilege_name"`
	Description *string `json:"description,omitempty"`
}

// Role codes identify the two system roles in authorization checks.
const (
	// RoleSchemeAdministrator grants access to scheme configuration and user management.
	RoleSchemeAdministrator = "SCHEME_ADMINISTRATOR"
	// RoleSchemeUser grants access to scheme operations.
	RoleSchemeUser = "SCHEME_USER"
)
