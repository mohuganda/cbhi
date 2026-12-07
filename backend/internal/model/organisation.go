package model

import "time"

type Organisation struct {
	ID                      int64      `json:"id"`
	Code                    string     `json:"code"`
	Name                    string     `json:"name"`
	TypeID                  int64      `json:"type_id"`
	TypeName                string     `json:"type_name"`
	ParentID                *int64     `json:"parent,omitempty"`
	LocationID              *int64     `json:"location,omitempty"`
	RegistrationNumber      *string    `json:"registration_number,omitempty"`
	TaxIdentificationNumber *string    `json:"tax_identification_number,omitempty"`
	PhoneNumber             *string    `json:"phone_number,omitempty"`
	Email                   *string    `json:"email,omitempty"`
	RegistrationDate        *time.Time `json:"registration_date,omitempty"`
	CreatedBy               string     `json:"created_by"`
	CreatedAt               time.Time  `json:"created_at"`
	OrganisationUnitID      *int64     `json:"organisation_unit_id,omitempty"`
	OrganisationUnitName    string     `json:"organisation_unit_name,omitempty"`
}

type OrganisationType struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}
