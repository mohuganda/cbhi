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

// A member assigned to a group after enrolling can have an unlinked policy_member.
// Resolve only the copayment, without changing the member's eligibility or enrollment.
func copaymentEnrollmentSQL(dateSQL string) string {
	return `COALESCE(policy_member.group_enrollment_id, (
		SELECT ge.id FROM group_member gm
		JOIN "group" g ON g.id = gm.group_id AND g.is_current AND LOWER(g.status) = 'active'
		JOIN group_enrollment ge ON ge.group_id = gm.group_id AND ge.policy_id = policy_member.policy_id
		WHERE gm.member_id = ` + GroupMemberSourceSQL("policy_member.member_id", dateSQL) + ` AND gm.is_current
			AND gm.join_date <= ` + dateSQL + ` AND (gm.exit_date IS NULL OR gm.exit_date >= ` + dateSQL + `)
			AND group_premium_covers(ge.id, ` + dateSQL + `)
		ORDER BY gm.join_date DESC, ge.start_date DESC, ge.id DESC LIMIT 1
	))`
}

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

	rows, err := r.db.Query(ctx, `SELECT DISTINCT ON (policy.effective_date, policy.id) policy.id, policy.policy_code,
		policy.name, policy.effective_date, policy.expiry_date,
		(SELECT json_agg(json_build_object('service_type', copayment.service_type, 'copayment_amount', copayment.copayment_amount))
			FROM group_enrollment_copayment copayment WHERE copayment.group_enrollment_id = `+copaymentEnrollmentSQL("$2::date")+`)
		FROM policy_member
		JOIN policy ON policy.id = policy_member.policy_id
 JOIN scheme ON scheme.id=policy.scheme_id AND scheme.is_current=TRUE
		WHERE policy_member.member_id = $1
			AND policy_member.is_current=TRUE AND LOWER(policy_member.status) = 'active'
			AND policy_member.effective_date <= $2
			AND (policy_member.expiry_date IS NULL OR policy_member.expiry_date >= $2)
			AND (policy_member.group_enrollment_id IS NULL OR group_premium_covers(policy_member.group_enrollment_id, $2::date))
			AND policy.is_current=TRUE AND LOWER(policy.status) = 'active'
			AND policy.effective_date <= $2
			AND (policy.expiry_date IS NULL OR policy.expiry_date >= $2)
		ORDER BY policy.effective_date DESC, policy.id DESC, (policy_member.group_enrollment_id IS NOT NULL) DESC, policy_member.effective_date DESC, policy_member.id DESC`, result.MemberID, asOf)
	if err != nil {
		return nil, fmt.Errorf("find active policies: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var policy model.EligiblePolicy
		policy.Services = make([]model.EligiblePolicyService, 0)
		if err := rows.Scan(&policy.ID, &policy.PolicyCode, &policy.Name, &policy.EffectiveDate, &policy.ExpiryDate, &policy.GroupCopayments); err != nil {
			return nil, fmt.Errorf("scan active policy: %w", err)
		}
		result.Policies = append(result.Policies, policy)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active policies: %w", err)
	}
	if len(result.Policies) == 0 {
		result.Reason = "NO_ACTIVE_POLICY"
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
		policy_service.quantity_limit,
		policy_service.amount_limit, policy_service.requires_authorization,
		policy_service.waiting_period_days, price.service_cost
		FROM policy_service
		JOIN policy ON policy.id = policy_service.policy_id
		JOIN scheme ON scheme.id = policy.scheme_id
		LEFT JOIN LATERAL (
			SELECT provider.id FROM provider
			WHERE provider.organisation_unit_id = scheme.organisation_unit_id
				AND provider.is_current AND LOWER(provider.status) = 'active'
			ORDER BY CASE WHEN LOWER(provider.accreditation_status) = 'accredited' THEN 0 ELSE 1 END,
				provider.id LIMIT 1
		) facility ON TRUE
		LEFT JOIN LATERAL (
			SELECT tariff.service_cost FROM provider_service tariff
			WHERE tariff.provider_id = facility.id AND tariff.service_id = policy_service.service_id
				AND tariff.is_current AND LOWER(tariff.status) = 'active'
				AND tariff.effective_from <= $3 AND (tariff.effective_to IS NULL OR tariff.effective_to >= $3)
			ORDER BY tariff.effective_from DESC, tariff.id DESC LIMIT 1
		) price ON TRUE
		JOIN service ON service.id = policy_service.service_id
		JOIN policy_member ON policy_member.policy_id = policy_service.policy_id
			AND policy_member.member_id = $1
		WHERE policy_service.policy_id = $2
			AND policy_service.is_current=TRUE AND LOWER(policy_service.status) = 'active'
			AND service.is_current=TRUE AND LOWER(service.status) = 'active'
			AND policy_member.is_current=TRUE AND LOWER(policy_member.status) = 'active'
			AND policy_member.effective_date <= $3
			AND (policy_member.expiry_date IS NULL OR policy_member.expiry_date >= $3)
			AND (policy_member.group_enrollment_id IS NULL OR group_premium_covers(policy_member.group_enrollment_id, $3::date))
			AND policy_member.effective_date + policy_service.waiting_period_days <= $3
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
			&item.CoveragePercentage, &item.QuantityLimit,
			&item.AmountLimit, &item.RequiresAuthorization, &item.WaitingPeriodDays, &item.ServiceCost); err != nil {
			return nil, fmt.Errorf("scan entitled service: %w", err)
		}
		if item.ServiceCost != nil {
			_, topUp := serviceCostSplit(roundMoney(*item.ServiceCost), item.CoveragePercentage)
			item.TopUpAmount = &topUp
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate entitled services: %w", err)
	}
	return items, nil
}
