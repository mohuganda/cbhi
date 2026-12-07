package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Uses actual database column types and constraints, with temporary fixtures only.
func TestEnrollmentPaymentTransaction(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE member(id bigint PRIMARY KEY,number text,updated_by text,updated_at timestamp,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE scheme(id bigint PRIMARY KEY,scheme_code text,is_current boolean DEFAULT TRUE,organisation_unit_id bigint);
 CREATE TEMP TABLE policy(id bigint PRIMARY KEY,scheme_id bigint,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE relationship_type(id bigint,code text,description text);
 CREATE TEMP TABLE policy_member(LIKE public.policy_member INCLUDING ALL);
 CREATE TEMP TABLE policy_premium(LIKE public.policy_premium INCLUDING ALL);
 CREATE TEMP TABLE premium_invoice(LIKE public.premium_invoice INCLUDING ALL);
 CREATE TEMP TABLE premium_payment(LIKE public.premium_payment INCLUDING ALL);
 INSERT INTO member VALUES(1,NULL,NULL,NULL),(2,NULL,NULL,NULL),(3,NULL,NULL,NULL),(4,NULL,NULL,NULL),(5,NULL,NULL,NULL),(6,NULL,NULL,NULL),(7,NULL,NULL,NULL),(8,NULL,NULL,NULL);
 INSERT INTO scheme VALUES(1,'PAY'); INSERT INTO policy VALUES(1,1);
 INSERT INTO relationship_type VALUES(1,'CHILD','Child');
 INSERT INTO policy_premium(policy_id,premium_amount,payment_frequency,effective_date,status,created_by)
 VALUES(1,100000,'MONTHLY','2026-01-01','ACTIVE','test');
 UPDATE policy_premium SET max_dependants=5;`)
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.NewPolicyMemberRepository(tx)
	date := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	payment := func(receipt, amount string) *model.EnrollmentPayment {
		return &model.EnrollmentPayment{ReceiptNumber: receipt, PaymentDate: "2026-09-15T12:00", TotalAmountPayable: json.Number("100000"), PaymentAmount: json.Number(amount), PaymentMethod: "CASH", PaidBy: "Member", PaymentReference: "ref"}
	}
	enroll := func(member int64, p *model.EnrollmentPayment) (*model.PolicyMember, error) {
		return repo.Enroll(ctx, &model.PolicyMember{MemberID: member, PolicyID: 1, IsPrincipal: true, EffectiveDate: date, Status: "active", CreatedBy: "authenticated-user", Payment: p})
	}
	principal, err := enroll(1, payment("receipt-1", "40000.50"))
	if err != nil {
		t.Fatal(err)
	}
	var balance, status, amount, actor, end string
	err = tx.QueryRow(ctx, `SELECT i.balance::text,i.status,p.payment_amount::text,p.created_by,i.billing_period_end::text FROM premium_invoice i JOIN premium_payment p ON p.premium_invoice_id=i.id WHERE i.principal_policy_member_id=$1`, principal.ID).Scan(&balance, &status, &amount, &actor, &end)
	if err != nil {
		t.Fatal(err)
	}
	if balance != "59999.50" || amount != "40000.50" || status != "PARTIALLY_PAID" || actor != "authenticated-user" || end != "2026-10-14" {
		t.Fatalf("incorrect invoice/payment: %s %s %s %s %s", balance, status, amount, actor, end)
	}
	for _, tc := range []struct {
		member int64
		p      *model.EnrollmentPayment
		want   error
	}{
		{2, payment("receipt-1", "100000"), repository.ErrDuplicateReceipt},
		{3, payment("receipt-3", "100000.01"), repository.ErrEnrollmentOverpayment},
		{4, nil, model.ErrInvalidEnrollmentPayment},
	} {
		_, err := enroll(tc.member, tc.p)
		if !errors.Is(err, tc.want) {
			t.Fatalf("wanted %v, got %v", tc.want, err)
		}
		var count int
		var number *string
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM policy_member WHERE member_id=$1),number FROM member WHERE id=$1`, tc.member).Scan(&count, &number); err != nil {
			t.Fatal(err)
		}
		if count != 0 || number != nil {
			t.Fatal("failed payment left enrollment or member number behind")
		}
	}
	// The principal's premium must cover a dependant place (Task 59).
	if _, err := tx.Exec(ctx, `UPDATE policy_member SET dependants_covered=1 WHERE id=$1`, principal.ID); err != nil {
		t.Fatal(err)
	}
	relationship := int64(1)
	_, err = repo.Enroll(ctx, &model.PolicyMember{MemberID: 5, PolicyID: 1, PrincipalPolicyMemberID: &principal.ID, RelationshipType: &relationship, EffectiveDate: date, Status: "active", CreatedBy: "authenticated-user"})
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM premium_payment`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("dependant produced a payment")
	}
	if _, err := tx.Exec(ctx, `UPDATE policy_premium SET status='INACTIVE'`); err != nil {
		t.Fatal(err)
	}
	if _, err := enroll(2, payment("no-premium", "100000")); !errors.Is(err, repository.ErrEnrollmentPremiumUnavailable) {
		t.Fatalf("missing premium: %v", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE policy_premium SET status='ACTIVE'`); err != nil {
		t.Fatal(err)
	}
	full, err := enroll(6, payment("receipt-full", "100000"))
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT balance::text,status FROM premium_invoice WHERE principal_policy_member_id=$1`, full.ID).Scan(&balance, &status); err != nil {
		t.Fatal(err)
	}
	if balance != "0.00" || status != "PAID" {
		t.Fatalf("full payment: %s %s", balance, status)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM premium_invoice`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatal("failed payments left invoices behind")
	}
	// Covered dependants may go up to the package maximum (5 here).
	for _, tc := range []struct {
		member     int64
		dependants int
		amount     string
	}{{2, 1, "175000"}, {3, 5, "250000"}} {
		p := payment("count-"+tc.amount, tc.amount)
		p.DependantsCovered = tc.dependants
		p.TotalAmountPayable = json.Number(tc.amount)
		result, err := enroll(tc.member, p)
		if err != nil {
			t.Fatal(err)
		}
		var stored int
		var total string
		if err := tx.QueryRow(ctx, `SELECT pm.dependants_covered,i.total_amount_payable::text FROM policy_member pm JOIN premium_invoice i ON i.principal_policy_member_id=pm.id WHERE pm.id=$1`, result.ID).Scan(&stored, &total); err != nil {
			t.Fatal(err)
		}
		if stored != tc.dependants || result.DependantsCovered != tc.dependants || total != tc.amount+".00" {
			t.Fatalf("incorrect count billing: count=%d response=%d total=%s", stored, result.DependantsCovered, total)
		}
	}
	// Over the maximum is rejected and leaves nothing behind.
	over := payment("too-many-dependants", "100000")
	over.DependantsCovered = 6
	if _, err := enroll(8, over); !errors.Is(err, repository.ErrTooManyCoveredDependants) {
		t.Fatalf("dependants above max_dependants: %v", err)
	}
	var leftover int
	var leftoverNumber *string
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM policy_member WHERE member_id=8),number FROM member WHERE id=8`).Scan(&leftover, &leftoverNumber); err != nil {
		t.Fatal(err)
	}
	if leftover != 0 || leftoverNumber != nil {
		t.Fatal("rejected dependant count left an enrollment or member number behind")
	}
	p := payment("negative-dependants", "100000")
	p.DependantsCovered = -1
	if _, err := enroll(4, p); !errors.Is(err, model.ErrInvalidCoveredDependants) {
		t.Fatalf("negative dependants: %v", err)
	}
	for _, tc := range []struct {
		member  int64
		status  string
		balance string
	}{{4, "WAIVED", "0.00"}, {7, "UNPAID", "100000.00"}} {
		p := &model.EnrollmentPayment{PaymentStatus: tc.status, TotalAmountPayable: "100000", WaiverReason: "Indigent household"}
		result, err := enroll(tc.member, p)
		if err != nil {
			t.Fatal(err)
		}
		var total string
		var payments int
		err = tx.QueryRow(ctx, `SELECT i.total_amount_payable::text,i.balance::text,i.status,
 (SELECT count(*) FROM premium_payment p WHERE p.premium_invoice_id=i.id)
 FROM premium_invoice i WHERE i.principal_policy_member_id=$1`, result.ID).Scan(&total, &balance, &status, &payments)
		if err != nil {
			t.Fatal(err)
		}
		if total != "100000.00" || balance != tc.balance || status != tc.status || payments != 0 {
			t.Fatalf("%s enrollment: total=%s balance=%s status=%s payments=%d", tc.status, total, balance, status, payments)
		}
		var remarks *string
		if err := tx.QueryRow(ctx, `SELECT remarks FROM premium_invoice WHERE principal_policy_member_id=$1`, result.ID).Scan(&remarks); err != nil {
			t.Fatal(err)
		}
		if wantRemark := tc.status == "WAIVED"; (remarks != nil && *remarks == "Waived: Indigent household") != wantRemark {
			t.Fatalf("%s invoice remarks = %v", tc.status, remarks)
		}
	}

}

func TestEnrollmentPaymentValidation(t *testing.T) {
	for _, amount := range []string{"-1", "1.001", "NaN", "1000000000000", "", "1e3"} {
		p := &model.EnrollmentPayment{ReceiptNumber: "receipt", PaymentDate: "2026-09-15T12:00", TotalAmountPayable: json.Number("100000"), PaymentAmount: json.Number(amount), PaymentMethod: "CASH", PaidBy: "Member"}
		if p.Validate() == nil {
			t.Fatalf("accepted invalid amount %q", amount)
		}
	}
}

func TestEnrollmentTotalPayableValidation(t *testing.T) {
	for _, total := range []string{"", "-1", "1.001", "NaN", "1000000000000", "1e3"} {
		p := &model.EnrollmentPayment{ReceiptNumber: "receipt", PaymentDate: "2026-09-15T12:00", TotalAmountPayable: json.Number(total), PaymentAmount: json.Number("0"), PaymentMethod: "CASH", PaidBy: "Member"}
		if p.Validate() == nil {
			t.Fatalf("accepted invalid total %q", total)
		}
	}
}
