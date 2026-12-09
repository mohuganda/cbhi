package model

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

type Group struct {
	MaleMembersSubmitted   bool `json:"-"`
	FemaleMembersSubmitted bool `json:"-"`

	TotalMembers  *int64 `json:"total_members"`
	MaleMembers   *int64 `json:"male_members"`
	FemaleMembers *int64 `json:"female_members"`

	ID                  int64       `json:"id"`
	UUID                pgtype.UUID `json:"uuid"`
	FacilityGroupNumber string      `json:"facility_group_number"`
	GroupNumber         string      `json:"group_number"`
	GroupName           string      `json:"group_name"`
	OrganisationUnitID  *int64      `json:"organisation_unit_id,omitempty"`
	FacilityName        *string     `json:"facility_name,omitempty"`
	GroupTypeID         int64       `json:"group_type_id"`
	RegistrationDate    *time.Time  `json:"registration_date,omitempty"`
	RegistrationNumber  *string     `json:"registration_number,omitempty"`
	PhoneNumber         *string     `json:"phone_number,omitempty"`
	Email               *string     `json:"email,omitempty"`
	Status              string      `json:"status"`
	CreatedAt           time.Time   `json:"created_at"`
	CreatedBy           string      `json:"created_by"`
	UpdatedAt           time.Time   `json:"updated_at"`
	UpdatedBy           *string     `json:"updated_by,omitempty"`
	IsCurrent           bool        `json:"is_current"`
	// Address is the group's primary location, used to pre-fill a new member's location.
	Address *GroupLocation `json:"address,omitempty"`
}

type GroupLocation struct {
	Country   *string `json:"country,omitempty"`
	SubRegion *string `json:"sub_region,omitempty"`
	District  *string `json:"district,omitempty"`
	County    *string `json:"county,omitempty"`
	SubCounty *string `json:"subcounty,omitempty"`
	Parish    *string `json:"parish,omitempty"`
	Village   *string `json:"village,omitempty"`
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
	UserID    int64
	Group     Group
	GroupType string
	Address   GroupAddress
	Members   []GroupMemberAssignment
}
