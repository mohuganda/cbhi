package model

import "time"

type Policy struct {
	Services      []PolicyService `json:"services,omitempty"`
	Premiums      []PolicyPremium `json:"premiums,omitempty"`
	ID            int64           `json:"id"`
	PolicyCode    string          `json:"policy_code"`
	Name          string          `json:"name"`
	Description   *string         `json:"description,omitempty"`
	SchemeID      int64           `json:"scheme_id"`
	SchemeName    string          `json:"scheme_name"`
	EffectiveDate time.Time       `json:"effective_date"`
	ExpiryDate    *time.Time      `json:"expiry_date,omitempty"`
	Status        string          `json:"status"`
	CreatedBy     string          `json:"created_by"`
	CreatedAt     time.Time       `json:"created_at"`
}

// PolicyService defines the benefits included in a package.
type PolicyService struct {
	ServiceName           string   `json:"service_name,omitempty"`
	ServiceCode           string   `json:"service_code,omitempty"`
	UnitPrice             *float64 `json:"unit_price"`
	ServiceID             int64    `json:"service_id"`
	CoveragePercentage    *float64 `json:"coverage_percentage"`
	CopaymentAmount       float64  `json:"copayment_amount"`
	QuantityLimit         *int32   `json:"quantity_limit"`
	AmountLimit           *float64 `json:"amount_limit"`
	RequiresAuthorization bool     `json:"requires_authorization"`
	WaitingPeriodDays     int32    `json:"waiting_period_days"`
	Status                string   `json:"status"`
}

type PolicyPremium struct {
	ID               int64    `json:"id,omitempty"`
	PremiumAmount    *float64 `json:"premium_amount"`
	PaymentFrequency string   `json:"payment_frequency"`
	EffectiveDate    string   `json:"effective_date"`
	ExpiryDate       *string  `json:"expiry_date"`
	Status           string   `json:"status"`
}

type ServiceOption struct {
	ID          int64    `json:"id"`
	ServiceCode string   `json:"service_code"`
	ServiceName string   `json:"service_name"`
	ServiceCost *float64 `json:"service_cost,omitempty"`
}
