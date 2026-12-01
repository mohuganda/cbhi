package model

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

type Group struct {
	TotalMembers  *int64 `json:"total_members"`
	MaleMembers   *int64 `json:"male_members"`
	FemaleMembers *int64 `json:"female_members"`

	ID                 int64       `json:"id"`
	UUID               pgtype.UUID `json:"uuid"`
	GroupNumber        string      `json:"group_number"`
	GroupName          string      `json:"group_name"`
	GroupTypeID        int64       `json:"group_type_id"`
	RegistrationDate   *time.Time  `json:"registration_date,omitempty"`
	RegistrationNumber *string     `json:"registration_number,omitempty"`
	PhoneNumber        *string     `json:"phone_number,omitempty"`
	Email              *string     `json:"email,omitempty"`
	Status             string      `json:"status"`
	CreatedAt          time.Time   `json:"created_at"`
	CreatedBy          string      `json:"created_by"`
	UpdatedAt          time.Time   `json:"updated_at"`
	UpdatedBy          *string     `json:"updated_by,omitempty"`
	IsCurrent          bool        `json:"is_current"`
	// OrganisationUnitID is the owning unit: the creator's primary unit.
	// Groups are visible through the organisation hierarchy from this unit.
	OrganisationUnitID *int64 `json:"organisation_unit_id,omitempty"`
}

type GroupAddress struct {
	Country            *string
	SubRegion          *string
	District           *string
	County             *string
	SubCounty          *string
	Parish             *string
	Village            *string
	PlotNumber         *string
	PostalAddress      *string
	Latitude           *float64
	Longitude          *float64
	IsPrimary          bool
	Status             string
	EffectiveStartDate time.Time
	EffectiveEndDate   *time.Time
}

type GroupRegistration struct {
	Group     Group
	GroupType string
	Address   GroupAddress
	Members   []GroupMemberAssignment
	// CreatorUserID is the authenticated user registering the group; the
	// group is owned by that user's primary organisation unit.
	CreatorUserID int64
}
