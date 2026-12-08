package model

import (
	"context"
	"regexp"
)

// Role is a selectable system access role.
type Role struct {
	ID          int64   `json:"id"`
	RoleCode    string  `json:"role_code"`
	RoleName    string  `json:"role_name"`
	Description *string `json:"description,omitempty"`
	MinLevel    int     `json:"min_level"`
	MaxLevel    int     `json:"max_level"`
	// Status is ACTIVE or INACTIVE; an inactive role grants nothing and can't be newly assigned.
	Status string `json:"status"`
}

// Privilege is a permission that roles grant.
type Privilege struct {
	ID          int64   `json:"id"`
	Code        string  `json:"privilege_code"`
	Name        string  `json:"privilege_name"`
	Description *string `json:"description,omitempty"`
}

// Role codes identify roles in authorization checks. Unlike role_name, which
// is a human-readable label that administrators may edit, role_code is a
// stable identifier, so renaming a role never changes who can do what.
const (
	// RoleSchemeAdministrator grants access to scheme configuration and user management.
	RoleSchemeAdministrator = "SCHEME_ADMINISTRATOR"
	RoleIMISAdministrator   = "IMIS_ADMINISTRATOR"
)

type scopePrivilegesKey struct{}

var privilegeCode = regexp.MustCompile(`^[A-Z][A-Z_]*$`)

// WithScopePrivileges records the privileges the current route requires, so scoped queries count only roles granting one.
func WithScopePrivileges(ctx context.Context, codes []string) context.Context {
	valid := make([]string, 0, len(codes))
	for _, code := range codes {
		if privilegeCode.MatchString(code) {
			valid = append(valid, code)
		}
	}
	return context.WithValue(ctx, scopePrivilegesKey{}, valid)
}

// ScopePrivileges returns the privileges recorded by WithScopePrivileges.
func ScopePrivileges(ctx context.Context) []string {
	codes, _ := ctx.Value(scopePrivilegesKey{}).([]string)
	return codes
}
