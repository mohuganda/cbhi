package model

import "time"

type AdministrativeCost struct {
	ID                 int64             `json:"id"`
	OrganisationUnitID int64             `json:"organisation_unit_id"`
	OrganisationName   string            `json:"organisation_name"`
	Month              string            `json:"month"`
	Amount             float64           `json:"amount"`
	Details            *FinancialDetails `json:"details,omitempty"`
	CreatedAt          time.Time         `json:"created_at"`
	UpdatedAt          time.Time         `json:"updated_at"`
}

// FinancialDetails combines entered financial data with registry-derived scheme and facility information.
type FinancialDetails struct {
	RecordID     int64              `json:"record_id,omitempty"`
	SchemeID     string             `json:"scheme_id"`
	SchemeName   string             `json:"scheme_name,omitempty"`
	District     string             `json:"district,omitempty"`
	Region       string             `json:"region,omitempty"`
	FacilityName string             `json:"facility_name,omitempty"`
	PeriodDate   string             `json:"period_date"`
	OnboardDate  string             `json:"onboard_date,omitempty"`
	Costs        []FinancialCost    `json:"costs,omitempty"`
	CostType     string             `json:"cost_type"`
	HRCost       *float64           `json:"hr_cost"`
	Revenues     []FinancialRevenue `json:"revenues"`
}
type FinancialRevenue struct {
	Type        string   `json:"type"`
	Category    string   `json:"category"`
	Source      string   `json:"source"`
	EntityName  string   `json:"entity_name"`
	Amount      *float64 `json:"amount"`
	Description string   `json:"description"`
}

type FinancialCost struct {
	Description string   `json:"description,omitempty"`
	Type        string   `json:"type"`
	Amount      *float64 `json:"amount"`
}
