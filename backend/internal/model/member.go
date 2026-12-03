package model

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

type Member struct {
	ID                      int64       `json:"id"`
	UUID                    pgtype.UUID `json:"uuid"`
	Number                  string      `json:"number"`
	NationalIDNumber        *string     `json:"national_id_number,omitempty"`
	FirstName               string      `json:"first_name"`
	LastName                string      `json:"last_name"`
	Gender                  *string     `json:"gender,omitempty"`
	Nationality             *string     `json:"nationality,omitempty"`
	DateOfBirth             time.Time   `json:"date_of_birth"`
	Deceased                bool        `json:"deceased"`
	DateOfDeath             *time.Time  `json:"date_of_death,omitempty"`
	PrimaryPhoneNumber      *string     `json:"primary_phone_number,omitempty"`
	AlternatePhoneNumber    *string     `json:"alternate_phone_number,omitempty"`
	Email                   *string     `json:"email,omitempty"`
	Occupation              *string     `json:"occupation,omitempty"`
	LevelOfEducation        *string     `json:"level_of_education,omitempty"`
	PhotoURL                *string     `json:"photo_url,omitempty"`
	BiometricID             *string     `json:"biometric_id,omitempty"`
	Status                  string      `json:"status"`
	IsCurrent               bool        `json:"is_current"`
	LocationID              *int64      `json:"location_id,omitempty"`
	CreatedAt               time.Time   `json:"created_at"`
	CreatedBy               string      `json:"created_by"`
	UpdatedBy               *string     `json:"updated_by,omitempty"`
	UpdatedAt               time.Time   `json:"updated_at"`
	GroupName               string      `json:"group_name,omitempty"`
	SchemeName              string      `json:"scheme_name,omitempty"`
	OrganisationName        string      `json:"organisation_name,omitempty"`
	RelationshipToPrincipal string      `json:"relationship_to_principal,omitempty"`
	IsPrincipal             bool        `json:"is_principal"`
}

type MemberAddress struct {
	Village            *string
	Country            *string
	SubRegion          *string
	District           *string
	County             *string
	SubCounty          *string
	Parish             *string
	AddressTypeCode    string
	PlotNumber         *string
	PostalAddress      *string
	Latitude           *float64
	Longitude          *float64
	IsPrimary          bool
	Status             string
	EffectiveStartDate time.Time
	EffectiveEndDate   *time.Time
}

type MemberRelationship struct {
	RelatedMemberNumber  string
	RelationshipTypeCode string
	IsDependent          bool
	EffectiveFrom        time.Time
	EffectiveTo          *time.Time
	Status               string
	IsCurrent            bool
}

type MemberRegistration struct {
	Member           Member
	Address          MemberAddress
	Relationship     *MemberRelationship
	GroupAssignment  *GroupMemberAssignment
	PolicyEnrollment *PolicyMember
}
