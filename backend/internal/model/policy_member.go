package model

import (
	"errors"
	"time"
)

type PolicyMember struct {
	DependantsCovered       int                `json:"dependants_covered"`
	Payment                 *EnrollmentPayment `json:"payment,omitempty"`
	ID                      int64              `json:"id"`
	MemberID                int64              `json:"member_id"`
	MemberNumber            string             `json:"member_number"`
	RelationshipType        *int64             `json:"relationship_type,omitempty"`
	PrincipalPolicyMemberID *int64             `json:"principal_policy_member_id,omitempty"`
	IsPrincipal             bool               `json:"is_principal"`
	EffectiveDate           time.Time          `json:"effective_date"`
	ExpiryDate              *time.Time         `json:"expiry_date,omitempty"`
	Status                  string             `json:"status"`
	PolicyID                int64              `json:"policy_id"`
	CreatedAt               time.Time          `json:"created_at"`
	CreatedBy               string             `json:"created_by"`
	PolicyCode              string             `json:"policy_code,omitempty"`
	SchemeName              string             `json:"scheme_name,omitempty"`
}

type PrincipalPolicyMember struct {
	PolicyMemberID int64  `json:"policy_member_id"`
	MemberID       int64  `json:"member_id"`
	MemberNumber   string `json:"member_number"`
	MemberName     string `json:"member_name"`
}

type RelationshipType struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

var (
	ErrCoverEndBeforeStart         = errors.New("cover end date cannot precede the cover start date")
	ErrCoverOutsidePackagePeriod   = errors.New("cover must start and end within the package validity period")
	ErrCoverOutsidePrincipalPeriod = errors.New("dependant cover must start and end within the principal member's cover period")
)

// ValidateCoverPeriod returns outside unless [start, end] fits in [windowStart, windowEnd]; nil ends are open-ended.
func ValidateCoverPeriod(start time.Time, end *time.Time, windowStart time.Time, windowEnd *time.Time, outside error) error {
	start, windowStart = dateOnly(start), dateOnly(windowStart)
	if end != nil && dateOnly(*end).Before(start) {
		return ErrCoverEndBeforeStart
	}
	if start.Before(windowStart) {
		return outside
	}
	if windowEnd == nil {
		return nil
	}
	limit := dateOnly(*windowEnd)
	if start.After(limit) || end == nil || dateOnly(*end).After(limit) {
		return outside
	}
	return nil
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
