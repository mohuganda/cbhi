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

var ErrEnrollmentPremiumUnavailable = errors.New("no package premium covers the selected start date; choose a date within a configured premium period")
var ErrEnrollmentOverpayment = errors.New("payment amount cannot exceed the total payable")
var ErrDuplicateReceipt = errors.New("receipt number has already been used")

// Called inside the enrollment transaction, including registration with enrollment.
func recordEnrollmentPayment(ctx context.Context, tx pgx.Tx, enrollment *model.PolicyMember, enrollmentID int64) error {
	if !enrollment.IsPrincipal {
		if enrollment.Payment != nil {
			return model.ErrInvalidEnrollmentPayment
		}
		return nil
	}
	p := enrollment.Payment
	if err := p.Validate(); err != nil {
		return err
	}
	var premiumID int64
	var amount string
	var end time.Time
	var overpayment bool
	var status string
	// Replaced premiums remain usable for their historical periods. Older
	// packages may have an initial premium stamped with the entry date.
	err := tx.QueryRow(ctx, `SELECT id, $5::numeric::text,
 LEAST(( $2::date + CASE UPPER(payment_frequency)
 WHEN 'MONTHLY' THEN INTERVAL '1 month' WHEN 'QUARTERLY' THEN INTERVAL '3 months'
 WHEN 'SEMI_ANNUALLY' THEN INTERVAL '6 months' WHEN 'ANNUALLY' THEN INTERVAL '1 year'
 END - INTERVAL '1 day')::date, expiry_date, $3::date),
 $4::numeric > $5::numeric,
 CASE WHEN $4::numeric=$5::numeric THEN 'PAID' ELSE 'PARTIALLY_PAID' END
 FROM policy_premium premium WHERE is_current=TRUE AND policy_id=$1
 AND (UPPER(status)='ACTIVE' OR (UPPER(status)='INACTIVE' AND expiry_date IS NOT NULL))
 AND (expiry_date IS NULL OR expiry_date >= $2::date)
 AND (effective_date <= $2::date OR (
     EXISTS (SELECT 1 FROM policy WHERE id=$1 AND effective_date <= $2::date
         AND (expiry_date IS NULL OR expiry_date >= $2::date))
     AND NOT EXISTS (SELECT 1 FROM policy_premium earlier WHERE earlier.policy_id=$1
         AND (earlier.effective_date, earlier.id) < (premium.effective_date, premium.id))
 ))
 AND UPPER(payment_frequency) IN ('MONTHLY','QUARTERLY','SEMI_ANNUALLY','ANNUALLY')
 ORDER BY effective_date DESC,id DESC LIMIT 1 FOR SHARE`, enrollment.PolicyID, enrollment.EffectiveDate, enrollment.ExpiryDate, p.PaymentAmount.String(), p.TotalAmountPayable.String()).Scan(&premiumID, &amount, &end, &overpayment, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEnrollmentPremiumUnavailable
	}
	if err != nil {
		return fmt.Errorf("resolve enrollment premium: %w", err)
	}
	if overpayment {
		return ErrEnrollmentOverpayment
	}
	if p.PaymentStatus != "" && p.PaymentStatus != status {
		return model.ErrInvalidEnrollmentPaymentStatus
	}
	if _, err := tx.Exec(ctx, `UPDATE policy_member SET dependants_covered=$2 WHERE id=$1`, enrollmentID, p.DependantsCovered); err != nil {
		return fmt.Errorf("save covered dependant count: %w", err)
	}
	var invoiceID int64
	err = tx.QueryRow(ctx, `INSERT INTO premium_invoice
 (invoice_number,policy_id,principal_policy_member_id,policy_premium_id,billing_period_start,billing_period_end,
 invoice_date,due_date,invoice_amount,total_amount_payable,balance,status,created_by)
 VALUES ('INV-' || gen_random_uuid()::text,$1,$2,$3,$4,$5,CURRENT_DATE,CURRENT_DATE,$6::numeric,$6::numeric,
 $6::numeric-$7::numeric,$9,$8)
 RETURNING id`, enrollment.PolicyID, enrollmentID, premiumID, enrollment.EffectiveDate, end, amount, p.PaymentAmount.String(), enrollment.CreatedBy, status).Scan(&invoiceID)
	if err != nil {
		return fmt.Errorf("create enrollment invoice: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO premium_payment
 (premium_invoice_id,receipt_number,payment_reference,payment_date,payment_amount,payment_method,payment_status,paid_by,created_by)
 VALUES($1,$2,NULLIF($3,''),$4::timestamp,$5::numeric,$6,'COMPLETED',$7,$8)`, invoiceID, p.ReceiptNumber, p.PaymentReference, p.PaymentDate, p.PaymentAmount.String(), p.PaymentMethod, p.PaidBy, enrollment.CreatedBy)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrDuplicateReceipt
	}
	if err != nil {
		return fmt.Errorf("record enrollment payment: %w", err)
	}
	return nil
}
