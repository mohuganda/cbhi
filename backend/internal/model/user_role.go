package model

import "time"

// UserRole contains the values needed when assigning a role to a user.
type UserRole struct {
	RoleName       string
	OrganizationID *int64
	IsPrimary      bool
	AssignedBy     string
}

// AccessReviewEntry is one user in an access review: what they hold and when they last signed in.
type AccessReviewEntry struct {
	UserUUID             string     `json:"user_uuid"`
	Username             string     `json:"username"`
	FullName             string     `json:"full_name"`
	Email                string     `json:"email"`
	Status               string     `json:"status"`
	IsActive             bool       `json:"is_active"`
	OrganisationUnitName string     `json:"organisation_unit_name"`
	CreatedAt            time.Time  `json:"created_at"`
	LastLoginAt          *time.Time `json:"last_login_at"`
	// InactiveDays counts from the last sign-in, or from account creation or the start of tracking.
	InactiveDays int                      `json:"inactive_days"`
	Assignments  []AccessReviewAssignment `json:"assignments"`
	Flags        []string                 `json:"flags"`
}

type AccessReviewAssignment struct {
	RoleCode   string     `json:"role_code"`
	RoleName   string     `json:"role_name"`
	AssignedAt time.Time  `json:"assigned_at"`
	AssignedBy string     `json:"assigned_by"`
	EndsAt     *time.Time `json:"ends_at"`
}

// Access review flags.
const (
	FlagDormant           = "dormant"
	FlagNeverSignedIn     = "never_signed_in"
	FlagInactiveWithRoles = "inactive_with_roles"
	FlagNoRoles           = "no_roles"
)
