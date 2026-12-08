package model

import "time"

type Scheme struct {
	ID                 int64      `json:"id"`
	SchemeCode         string     `json:"scheme_code"`
	Name               string     `json:"name"`
	SchemeType         string     `json:"scheme_type"`
	Description        *string    `json:"description,omitempty"`
	RegistrationNumber *string    `json:"registration_number,omitempty"`
	StartDate          *time.Time `json:"start_date,omitempty"`
	EndDate            *time.Time `json:"end_date,omitempty"`
	Status             string     `json:"status"`
	IsActive           bool       `json:"is_active"`
	CreatedAt          time.Time  `json:"created_at"`
	CreatedBy          *int64     `json:"created_by,omitempty"`
	OrganisationID     int64      `json:"organisation_id"`
	OrganisationName   string     `json:"organisation_name"`
	// Packages registered together with a new scheme, in the same transaction.
	Packages []Policy `json:"packages,omitempty"`
}
