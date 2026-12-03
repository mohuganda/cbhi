package model

// Role is a selectable system access role.
type Role struct {
	ID       int64  `json:"id"`
	RoleName string `json:"role_name"`
}

// Role codes identify roles in authorization checks. Unlike role_name, which
// is a human-readable label that administrators may edit, role_code is a
// stable identifier, so renaming a role never changes who can do what.
const (
	// RoleSchemeAdministrator grants access to scheme configuration and user management.
	RoleSchemeAdministrator = "SCHEME_ADMINISTRATOR"
	// RoleIMISAdministrator grants access to every organisation unit.
	RoleIMISAdministrator = "IMIS_ADMINISTRATOR"
)
