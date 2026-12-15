package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrNoActivePolicyEnrollment = errors.New("member has no active enrollment in the selected policy")
var ErrEncounterProviderNotFound = errors.New("no active provider is configured for the policy organisation")

// ErrEncounterInProgress: a member can have any number of encounters a day, but
// only one in progress at a time, so services are recorded against the right visit.
var ErrEncounterInProgress = errors.New("member already has an encounter in progress; complete or cancel it before starting another")

type EncounterRepository struct{ db DBTX }

var ErrGroupEncounterCopayment = errors.New("the amount received must match the group copayment for this encounter")

// The handler validates the payment method and receipt for every submitted amount.
// Only the enrollment lookup can tell whether omitting the payment is allowed.
func checkGroupCopayment(due, received *float64) error {
	if due == nil || (*due == 0 && received == nil) {
		return nil
	}
	if received == nil || *received != *due {
		return fmt.Errorf("%w (UGX %.2f)", ErrGroupEncounterCopayment, *due)
	}
	return nil
}

func NewEncounterRepository(db DBTX) *EncounterRepository { return &EncounterRepository{db: db} }

func (r *EncounterRepository) Start(ctx context.Context, input *model.StartEncounter) (*model.ServiceEncounter, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("start encounter: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin encounter transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock the member before checking and inserting. This serializes concurrent
	// start requests for the same member and prevents double-click duplicates.
	var memberID int64
	err = tx.QueryRow(ctx, `SELECT id FROM member WHERE is_current=TRUE AND number = $1 FOR UPDATE`, input.MemberNumber).Scan(&memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoActivePolicyEnrollment
	}
	if err != nil {
		return nil, fmt.Errorf("lock encounter member: %w", err)
	}
	var inProgress bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM service_encounter
		JOIN policy_member ON policy_member.id = service_encounter.policy_member_id
		WHERE service_encounter.is_current=TRUE AND policy_member.member_id = $1
			AND service_encounter.encounter_date = CURRENT_DATE AND service_encounter.status = 'IN_PROGRESS'
	)`, memberID).Scan(&inProgress); err != nil {
		return nil, fmt.Errorf("check encounter in progress: %w", err)
	}
	if inProgress {
		return nil, ErrEncounterInProgress
	}

	var policyMemberID, organisationID int64
	var copaymentDue *float64
	err = tx.QueryRow(ctx, `SELECT policy_member.id, scheme.organisation_unit_id, copayment.copayment_amount
		FROM policy_member
		JOIN policy ON policy.id = policy_member.policy_id
		JOIN scheme ON scheme.id = policy.scheme_id
		JOIN member ON member.id = policy_member.member_id
		LEFT JOIN group_enrollment_copayment copayment ON copayment.group_enrollment_id = `+copaymentEnrollmentSQL("CURRENT_DATE")+`
			AND copayment.service_type = CASE $3::text WHEN 'INPATIENT' THEN 'IPD' WHEN 'OUTPATIENT' THEN 'OPD' END
		WHERE scheme.is_current=TRUE AND policy_member.member_id = $1 AND policy.id = $2
			AND LOWER(member.status) = 'active' AND member.is_current = TRUE AND member.deceased = FALSE
			AND policy_member.is_current=TRUE AND LOWER(policy_member.status) = 'active'
			AND policy_member.effective_date <= CURRENT_DATE
			AND (policy_member.expiry_date IS NULL OR policy_member.expiry_date >= CURRENT_DATE)
 AND (policy_member.group_enrollment_id IS NULL OR group_premium_covers(policy_member.group_enrollment_id, CURRENT_DATE))
			AND policy.is_current=TRUE AND LOWER(policy.status) = 'active' AND policy.effective_date <= CURRENT_DATE
			AND (policy.expiry_date IS NULL OR policy.expiry_date >= CURRENT_DATE)
		ORDER BY (policy_member.group_enrollment_id IS NOT NULL) DESC, policy_member.effective_date DESC, policy_member.id DESC LIMIT 1`, memberID, input.PolicyID, input.EncounterType).
		Scan(&policyMemberID, &organisationID, &copaymentDue)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoActivePolicyEnrollment
	}
	if err != nil {
		return nil, fmt.Errorf("resolve encounter enrollment: %w", err)
	}

	if err := checkGroupCopayment(copaymentDue, input.CopaymentAmount); err != nil {
		return nil, err
	}

	var providerID int64
	var providerName string
	err = tx.QueryRow(ctx, `SELECT provider.id, organisation_unit_hierrachy.org_unit_name
		FROM provider JOIN organisation_unit_hierrachy ON organisation_unit_hierrachy.id = provider.organisation_unit_id
		WHERE provider.organisation_unit_id = $1 AND provider.is_current=TRUE AND LOWER(provider.status) = 'active'
		ORDER BY CASE WHEN LOWER(provider.accreditation_status) = 'accredited' THEN 0 ELSE 1 END,
			provider.id LIMIT 1`, organisationID).Scan(&providerID, &providerName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEncounterProviderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("resolve encounter provider: %w", err)
	}

	item := &model.ServiceEncounter{ProviderName: providerName}
	err = tx.QueryRow(ctx, `INSERT INTO service_encounter (
		encounter_number, policy_member_id, provider_id, encounter_type,
		encounter_date, status, notes, created_by, copayment_amount, copayment_method, copayment_receipt_number)
	VALUES ('ENC-' || TO_CHAR(clock_timestamp(), 'YYYYMMDDHH24MISSMS') || '-' ||
		UPPER(SUBSTRING(gen_random_uuid()::text, 1, 8)), $1, $2, $3,
		CURRENT_DATE, 'IN_PROGRESS', $4, $5, $6, $7, $8)
	RETURNING id, encounter_number, policy_member_id, provider_id, encounter_type,
		encounter_date, started_at, completed_at, status, notes, created_at, created_by, copayment_amount, copayment_method, copayment_receipt_number`,
		policyMemberID, providerID, input.EncounterType, input.Notes, input.CreatedBy, input.CopaymentAmount, input.CopaymentMethod, input.CopaymentReceiptNumber).
		Scan(&item.ID, &item.EncounterNumber, &item.PolicyMemberID, &item.ProviderID,
			&item.EncounterType, &item.EncounterDate, &item.StartedAt,
			&item.CompletedAt, &item.Status, &item.Notes, &item.CreatedAt, &item.CreatedBy,
			&item.CopaymentAmount, &item.CopaymentMethod, &item.CopaymentReceiptNumber)
	if err != nil {
		return nil, fmt.Errorf("start service encounter: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit encounter transaction: %w", err)
	}
	return item, nil
}
