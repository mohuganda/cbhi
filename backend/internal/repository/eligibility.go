package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type EligibilityRepository struct{ db DBTX }

func NewEligibilityRepository(db DBTX) *EligibilityRepository {
	return &EligibilityRepository{db: db}
}

func (r *EligibilityRepository) Determine(ctx context.Context, memberNumber string, asOf time.Time) (*model.MemberEligibility, error) {
	result := &model.MemberEligibility{AsOfDate: asOf, Policies: make([]model.EligiblePolicy, 0)}
	var memberStatus string
	var current, deceased bool
	err := r.db.QueryRow(ctx, `SELECT id, COALESCE(number, ''),
		CONCAT_WS(' ', first_name, last_name), status, is_current, deceased
		FROM member WHERE is_current=TRUE AND number = $1`, memberNumber).Scan(&result.MemberID, &result.MemberNumber, &result.MemberName, &memberStatus, &current, &deceased)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMemberNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find member for eligibility: %w", err)
	}
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM service_encounter
			JOIN policy_member ON policy_member.id = service_encounter.policy_member_id
			WHERE service_encounter.is_current=TRUE AND policy_member.member_id = $1 AND service_encounter.encounter_date = $2
		), EXISTS (
			SELECT 1 FROM service_encounter
			JOIN policy_member ON policy_member.id = service_encounter.policy_member_id
			WHERE service_encounter.is_current=TRUE AND policy_member.member_id = $1 AND service_encounter.encounter_date = $2
				AND service_encounter.status = 'IN_PROGRESS'
		)`, result.MemberID, asOf).Scan(&result.HasEncounterToday, &result.EncounterActive); err != nil {
		return nil, fmt.Errorf("find member encounter status: %w", err)
	}
	if !strings.EqualFold(memberStatus, "active") || !current || deceased {
		result.Reason = "MEMBER_INACTIVE"
		return result, nil
	}

	// Only paid enrolments give cover.
	rows, err := r.db.Query(ctx, `SELECT policy.id, policy.policy_code,
		policy.name, policy.effective_date, policy.expiry_date, bool_or(`+paidCover("policy_member")+`)
		FROM policy_member
		JOIN policy ON policy.id = policy_member.policy_id
 JOIN scheme ON scheme.id=policy.scheme_id AND scheme.is_current=TRUE
		WHERE policy_member.member_id = $1
			AND policy_member.is_current=TRUE AND LOWER(policy_member.status) = 'active'
			AND policy_member.effective_date <= $2
			AND (policy_member.expiry_date IS NULL OR policy_member.expiry_date >= $2)
			AND policy.is_current=TRUE AND LOWER(policy.status) = 'active'
			AND policy.effective_date <= $2
			AND (policy.expiry_date IS NULL OR policy.expiry_date >= $2)
		GROUP BY policy.id, policy.policy_code, policy.name, policy.effective_date, policy.expiry_date
		ORDER BY policy.effective_date DESC, policy.id DESC`, result.MemberID, asOf)
	if err != nil {
		return nil, fmt.Errorf("find active policies: %w", err)
	}
	defer rows.Close()
	unpaid := 0
	for rows.Next() {
		var policy model.EligiblePolicy
		var paid bool
		policy.Services = make([]model.EligiblePolicyService, 0)
		if err := rows.Scan(&policy.ID, &policy.PolicyCode, &policy.Name, &policy.EffectiveDate, &policy.ExpiryDate, &paid); err != nil {
			return nil, fmt.Errorf("scan active policy: %w", err)
		}
		if !paid {
			unpaid++
			continue
		}
		result.Policies = append(result.Policies, policy)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active policies: %w", err)
	}
	if len(result.Policies) == 0 {
		result.Reason = "NO_ACTIVE_POLICY"
		if unpaid > 0 {
			result.Reason = "PREMIUM_UNPAID"
		}
		return result, nil
	}

	for i := range result.Policies {
		services, err := r.servicesForPolicy(ctx, result.MemberID, result.Policies[i].ID, asOf)
		if err != nil {
			return nil, err
		}
		result.Policies[i].Services = services
	}
	result.Eligible = true
	result.Reason = "ELIGIBLE"
	return result, nil
}

func (r *EligibilityRepository) servicesForPolicy(ctx context.Context, memberID, policyID int64, asOf time.Time) ([]model.EligiblePolicyService, error) {
	rows, err := r.db.Query(ctx, `SELECT DISTINCT policy_service.id, service.id,
		service.service_code, service.service_type, service.service_name,
		service.description, policy_service.coverage_percentage,
		policy_service.copayment_amount, policy_service.quantity_limit,
		policy_service.amount_limit, policy_service.requires_authorization,
		policy_service.waiting_period_days
		FROM policy_service
		JOIN service ON service.id = policy_service.service_id
		JOIN policy_member ON policy_member.policy_id = policy_service.policy_id
			AND policy_member.member_id = $1
		WHERE policy_service.policy_id = $2
			AND policy_service.is_current=TRUE AND LOWER(policy_service.status) = 'active'
			AND service.is_current=TRUE AND LOWER(service.status) = 'active'
			AND policy_member.is_current=TRUE AND LOWER(policy_member.status) = 'active'
			AND policy_member.effective_date <= $3
			AND (policy_member.expiry_date IS NULL OR policy_member.expiry_date >= $3)
			AND policy_member.effective_date + policy_service.waiting_period_days <= $3
			AND `+paidCover("policy_member")+`
		ORDER BY service.service_name, service.id`, memberID, policyID, asOf)
	if err != nil {
		return nil, fmt.Errorf("list entitled services: %w", err)
	}
	defer rows.Close()
	items := make([]model.EligiblePolicyService, 0)
	for rows.Next() {
		var item model.EligiblePolicyService
		if err := rows.Scan(&item.PolicyServiceID, &item.ServiceID, &item.ServiceCode,
			&item.ServiceType, &item.ServiceName, &item.Description,
			&item.CoveragePercentage, &item.CopaymentAmount, &item.QuantityLimit,
			&item.AmountLimit, &item.RequiresAuthorization, &item.WaitingPeriodDays); err != nil {
			return nil, fmt.Errorf("scan entitled service: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate entitled services: %w", err)
	}
	return items, nil
}

// paidCover is true when the principal's latest invoice is PAID or WAIVED, or it has no invoice.
func paidCover(pm string) string {
	principal := "COALESCE(" + pm + ".principal_policy_member_id, " + pm + ".id)"
	return `(NOT EXISTS (SELECT 1 FROM premium_invoice cover_invoice WHERE cover_invoice.principal_policy_member_id = ` + principal + `)
	OR (SELECT UPPER(latest_invoice.status) FROM premium_invoice latest_invoice
		WHERE latest_invoice.principal_policy_member_id = ` + principal + `
		ORDER BY latest_invoice.billing_period_start DESC, latest_invoice.id DESC LIMIT 1) IN ('PAID', 'WAIVED'))`
}
