package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrGroupEnrollmentPeriod = errors.New("group enrollment dates must fall within an active and accessible package's validity period")
var ErrGroupEnrollmentFutureStart = errors.New("group package start date cannot be in the future")

func insertGroupEnrollment(ctx context.Context, tx pgx.Tx, groupID, userID int64, actor string, enrollment *model.GroupEnrollment) (*model.GroupEnrollment, error) {
	created := *enrollment
	err := tx.QueryRow(ctx, schemeOrganisationUnits+`INSERT INTO group_enrollment
		(group_id, policy_id, start_date, end_date, created_by)
		SELECT $2, policy.id, $4::text::date, $5::text::date, $6`+enrollmentPolicyScope+`
		AND policy.id = $3 AND policy.effective_date <= $4::text::date
		AND (policy.expiry_date IS NULL OR policy.expiry_date >= $5::text::date)
		RETURNING id`, userID, groupID, enrollment.PolicyID, enrollment.StartDate, enrollment.EndDate, actor).Scan(&created.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGroupEnrollmentPeriod
	}
	if err != nil {
		var constraintError *pgconn.PgError
		if errors.As(err, &constraintError) && constraintError.Code == "23514" && constraintError.ConstraintName == "group_enrollment_start_date_not_future" {
			return nil, ErrGroupEnrollmentFutureStart
		}
		return nil, fmt.Errorf("create group enrollment: %w", err)
	}
	for _, copayment := range enrollment.Copayments {
		if _, err := tx.Exec(ctx, `INSERT INTO group_enrollment_copayment
			(group_enrollment_id, service_type, copayment_amount)
			VALUES ($1, $2, $3::text::numeric)`, created.ID, copayment.ServiceType, copayment.Amount.String()); err != nil {
			return nil, fmt.Errorf("create group copayment: %w", err)
		}
	}
	if enrollment.Premium != nil {
		if err := initializeGroupPremium(ctx, tx, &created, actor); err != nil {
			return nil, err
		}
		created.Premium = nil
	}
	return &created, nil
}

func initializeGroupPremium(ctx context.Context, tx pgx.Tx, enrollment *model.GroupEnrollment, actor string) error {
	premium := enrollment.Premium
	var matchesQuote bool
	err := tx.QueryRow(ctx, `SELECT premium_amount = $3::text::numeric
		FROM policy_premium
		WHERE policy_id = $1 AND is_current AND LOWER(status) = 'active'
		AND effective_date <= $2::text::date AND (expiry_date IS NULL OR expiry_date >= $2::text::date)
		ORDER BY effective_date DESC, id DESC LIMIT 1 FOR SHARE`,
		enrollment.PolicyID, enrollment.StartDate, premium.QuotedAmount.String()).Scan(&matchesQuote)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEnrollmentPremiumUnavailable
	}
	if err != nil {
		return err
	}
	if !matchesQuote {
		return ErrGroupPremiumChanged
	}
	start, err := time.Parse(time.DateOnly, enrollment.StartDate)
	if err != nil {
		return ErrGroupEnrollmentPeriod
	}
	end, err := time.Parse(time.DateOnly, enrollment.EndDate)
	if err != nil {
		return ErrGroupEnrollmentPeriod
	}
	schedule, err := premium.Schedule(start, end)
	if err != nil {
		return err
	}
	invoiceID, err := insertGroupPremium(ctx, tx, enrollment.ID, actor, schedule, premium.PaymentType)
	if err != nil || premium.InitialPayment == nil {
		return err
	}
	return insertGroupPayment(ctx, tx, invoiceID, actor, *premium.InitialPayment)
}

var ErrGroupPremiumChanged = errors.New("the package premium changed; reload the package and review the amount before saving")
var ErrGroupEnrollmentNotFound = errors.New("group enrollment not found")
var ErrGroupPremiumConflict = errors.New("invoice or receipt already exists, or payment exceeds the outstanding premium")
var ErrGroupPremiumUnpaid = errors.New("the group premium schedule has outstanding amounts due")
var ErrInvalidGroupCoverage = errors.New("member or principal, package, or coverage dates do not match the group enrollment")

const groupEnrollmentScope = ` FROM group_enrollment
	JOIN "group" ON "group".id = group_enrollment.group_id
	JOIN accessible ON accessible.id = "group".organisation_unit_id
	WHERE "group".is_current AND group_enrollment.id = $2`

func (r *GroupRepository) GroupPremium(ctx context.Context, userID, enrollmentID int64) (*model.GroupPremiumSchedule, error) {
	var result *model.GroupPremiumSchedule
	err := r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT
		(SELECT json_build_object('payment_frequency', invoice.payment_frequency,
			'initial_payment_type', invoice.initial_payment_type,
			'initial_payment', (SELECT json_build_object(
				'amount_received', payment.amount_received, 'payment_date', payment.payment_date,
				'payment_method', payment.payment_method, 'receipt_number', payment.receipt_number,
				'payment_reference', COALESCE(payment.payment_reference, ''))
				FROM group_premium_payment payment
				WHERE payment.group_premium_invoice_id = invoice.id AND invoice.initial_payment_type IN ('FULL', 'PARTIAL')
				ORDER BY payment.id LIMIT 1),
			'total_premium_amount', invoice.total_premium_amount,
			'installments', (SELECT json_agg(json_build_object('due_date', installment.due_date,
				'amount_due', installment.amount_due, 'amount_paid', COALESCE((
					SELECT SUM(allocation.amount_applied) FROM group_premium_payment_allocation allocation
					WHERE allocation.group_premium_installment_id = installment.id), 0))
				ORDER BY installment.due_date) FROM group_premium_installment installment
				WHERE installment.group_premium_invoice_id = invoice.id))
			FROM group_premium_invoice invoice WHERE invoice.group_enrollment_id = group_enrollment.id)`+
		groupEnrollmentScope, userID, enrollmentID).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGroupEnrollmentNotFound
	}
	return result, err
}

func (r *GroupRepository) CreateGroupPremium(ctx context.Context, userID, enrollmentID int64, actor string, schedule model.GroupPremiumSchedule) error {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("group billing requires transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var start, end string
	err = tx.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT start_date::text, end_date::text`+
		groupEnrollmentScope, userID, enrollmentID).Scan(&start, &end)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrGroupEnrollmentNotFound
	}
	if err != nil {
		return err
	}
	if schedule.Installments[0].DueDate > start || schedule.Installments[len(schedule.Installments)-1].DueDate > end {
		return ErrGroupEnrollmentPeriod
	}
	if _, err := insertGroupPremium(ctx, tx, enrollmentID, actor, schedule, ""); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertGroupPremium(ctx context.Context, tx pgx.Tx, enrollmentID int64, actor string, schedule model.GroupPremiumSchedule, initialPaymentType string) (int64, error) {
	var invoiceID int64
	err := tx.QueryRow(ctx, `INSERT INTO group_premium_invoice
		(group_enrollment_id, total_premium_amount, payment_frequency, created_by, initial_payment_type)
		VALUES ($1, $2::text::numeric, $3, $4, NULLIF($5, '')) ON CONFLICT (group_enrollment_id) DO NOTHING
		RETURNING id`, enrollmentID, schedule.TotalPremium.String(), schedule.PaymentFrequency, actor, initialPaymentType).Scan(&invoiceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrGroupPremiumConflict
	}
	if err != nil {
		return 0, err
	}
	for _, item := range schedule.Installments {
		_, err := tx.Exec(ctx, `INSERT INTO group_premium_installment
			(group_premium_invoice_id, due_date, amount_due)
			VALUES ($1, $2::text::date, $3::text::numeric)`, invoiceID, item.DueDate, item.AmountDue.String())
		if err != nil {
			return 0, err
		}
	}
	return invoiceID, nil
}

func (r *GroupRepository) PayGroupPremium(ctx context.Context, userID, enrollmentID int64, actor string, payment model.GroupPremiumPayment) error {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("group payments require transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var invoiceID int64
	err = tx.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT invoice.id FROM group_premium_invoice invoice
		WHERE invoice.group_enrollment_id = (SELECT group_enrollment.id`+groupEnrollmentScope+`)
		FOR UPDATE`, userID, enrollmentID).Scan(&invoiceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrGroupEnrollmentNotFound
	}
	if err != nil {
		return err
	}
	if err := insertGroupPayment(ctx, tx, invoiceID, actor, payment); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertGroupPayment(ctx context.Context, tx pgx.Tx, invoiceID int64, actor string, payment model.GroupPremiumPayment) error {
	var paymentID int64
	err := tx.QueryRow(ctx, `INSERT INTO group_premium_payment (group_premium_invoice_id,
		receipt_number, payment_reference, payment_date, payment_method, amount_received, created_by)
		SELECT id, $2, NULLIF($3, ''), $4::text::date, $5, $6::text::numeric, $7
		FROM group_premium_invoice invoice WHERE id = $1
		AND $6::text::numeric <= total_premium_amount - COALESCE((
			SELECT SUM(amount_received) FROM group_premium_payment WHERE group_premium_invoice_id = invoice.id), 0)
		AND $4::text::date <= CURRENT_DATE
		ON CONFLICT (receipt_number) DO NOTHING RETURNING id`, invoiceID, payment.ReceiptNumber,
		payment.PaymentReference, payment.PaymentDate, payment.PaymentMethod, payment.AmountReceived.String(), actor).Scan(&paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrGroupPremiumConflict
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `WITH balances AS (
		SELECT installment.id, installment.due_date, installment.amount_due - COALESCE((
			SELECT SUM(amount_applied) FROM group_premium_payment_allocation
			WHERE group_premium_installment_id = installment.id), 0) AS outstanding
		FROM group_premium_installment installment WHERE group_premium_invoice_id = $1
	), allocations AS (
		SELECT id, LEAST(outstanding, $3::text::numeric - COALESCE(
			SUM(outstanding) OVER (ORDER BY due_date ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0)) AS amount
		FROM balances
	)
	INSERT INTO group_premium_payment_allocation
		(group_premium_invoice_id, group_premium_payment_id, group_premium_installment_id, amount_applied)
	SELECT $1, $2, id, amount FROM allocations WHERE amount > 0`, invoiceID, paymentID, payment.AmountReceived.String())
	return err
}

func validateGroupCoverage(ctx context.Context, tx pgx.Tx, item *model.PolicyMember, requirePayment bool) error {
	if item.GroupEnrollmentID == nil {
		return nil
	}
	var valid, paid bool
	err := tx.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT
		group_enrollment.policy_id = $3
		AND $4::date BETWEEN start_date AND end_date
		AND $5::date BETWEEN $4::date AND end_date
		AND EXISTS (SELECT 1 FROM group_member membership
			WHERE membership.group_id = group_enrollment.group_id AND membership.member_id = COALESCE(
				(SELECT own.member_id FROM group_member own WHERE own.member_id=$6 AND own.is_current
				 AND own.join_date<=$4::date AND (own.exit_date IS NULL OR own.exit_date>=$4::date) LIMIT 1),
				(SELECT principal.member_id FROM policy_member principal
				 WHERE principal.id=$7 AND principal.policy_id=$3 AND principal.is_current AND principal.is_principal
				 AND principal.group_enrollment_id=$2 AND LOWER(principal.status)='active'))
			AND membership.is_current AND membership.join_date <= $4::date
			AND (membership.exit_date IS NULL OR membership.exit_date >= $4::date)),
		group_premium_covers(group_enrollment.id, GREATEST(CURRENT_DATE, $4::date))`+
		groupEnrollmentScope, item.EnrollmentUserID, item.GroupEnrollmentID, item.PolicyID, item.EffectiveDate,
		item.ExpiryDate, item.MemberID, item.PrincipalPolicyMemberID).Scan(&valid, &paid)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !valid) {
		return ErrInvalidGroupCoverage
	}
	if err != nil {
		return err
	}
	if requirePayment && !paid {
		return ErrGroupPremiumUnpaid
	}
	return nil
}
