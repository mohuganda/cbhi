package model

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// User represents an account that can access the CBHF system.
type User struct {
	OrganisationUnitName string           `json:"organisation_unit_name,omitempty"`
	OrganisationUnitID   int64            `json:"organisation_unit_id,omitempty"`
	ID                   int64            `json:"id"`
	UUID                 pgtype.UUID      `json:"uuid"`
	Username             string           `json:"username"`
	PasswordHash         string           `json:"-"`
	FirstName            *string          `json:"first_name,omitempty"`
	MiddleName           *string          `json:"middle_name,omitempty"`
	LastName             *string          `json:"last_name,omitempty"`
	Email                string           `json:"email"`
	PhoneNumber          *string          `json:"phone_number,omitempty"`
	Status               string           `json:"status"`
	IsActive             bool             `json:"is_active"`
	MemberID             *int64           `json:"member_id,omitempty"`
	LocationID           *int64           `json:"location_id,omitempty"`
	Gender               *string          `json:"gender,omitempty"`
	CreatedBy            string           `json:"created_by"`
	CreatedAt            time.Time        `json:"created_at"`
	UpdatedBy            *string          `json:"updated_by,omitempty"`
	UpdatedAt            time.Time        `json:"updated_at"`
	Roles                []string         `json:"roles"`
	RoleAssignments      []RoleAssignment `json:"role_assignments"`
}
