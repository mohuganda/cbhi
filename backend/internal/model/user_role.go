package model

// UserRole contains the values needed when assigning a role to a user.
type UserRole struct {
	RoleName       string
	OrganizationID *int64
	// OrganisationUnitID is where the role applies.
	OrganisationUnitID *int64
	IsPrimary          bool
	AssignedBy         string
}

// RoleAssignment is a role held at an organisation unit; a nil unit means the user's primary unit.
type RoleAssignment struct {
	RoleName             string `json:"role_name"`
	OrganisationUnitID   *int64 `json:"organisation_unit_id"`
	OrganisationUnitName string `json:"organisation_unit_name,omitempty"`
	// RoleStatus is set when listing; an INACTIVE role's assignment grants nothing until the role is activated.
	RoleStatus string `json:"role_status,omitempty"`
}
