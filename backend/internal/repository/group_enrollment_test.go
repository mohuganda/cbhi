package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

func TestGroupPremiumPartialPayments(t *testing.T) {
	url := os.Getenv("CBHI_GROUP_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set CBHI_GROUP_TEST_DATABASE_URL to an isolated PostgreSQL database")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE SCHEMA group_premium_test; SET search_path TO group_premium_test, public`)
	defer exec(`DROP SCHEMA group_premium_test CASCADE`)
	exec(`
	CREATE TABLE "group" (id bigint PRIMARY KEY, organisation_unit_id bigint, is_current boolean);
	CREATE TABLE policy (id bigint PRIMARY KEY, scheme_id bigint, effective_date date, expiry_date date, is_current boolean, status text);
	CREATE TABLE policy_premium (id bigint PRIMARY KEY, policy_id bigint, premium_amount numeric(14,2), effective_date date, expiry_date date, is_current boolean, status text);
	INSERT INTO policy_premium VALUES (1, 1, 300000.01, '2020-01-01', NULL, TRUE, 'ACTIVE');
	CREATE TABLE scheme (id bigint PRIMARY KEY, organisation_unit_id bigint, is_current boolean, status text, is_active boolean);
	CREATE TABLE policy_member (id bigint PRIMARY KEY, policy_id bigint, member_id bigint,
		principal_policy_member_id bigint, is_principal boolean, status text DEFAULT 'active',
		is_current boolean DEFAULT TRUE, effective_date date DEFAULT '2020-01-01', expiry_date date);
	INSERT INTO policy_member(id,policy_id,member_id,principal_policy_member_id,is_principal)
		VALUES (1,1,42,NULL,TRUE),(2,1,44,1,FALSE),(3,1,45,1,FALSE);
	CREATE TABLE group_member (group_id bigint, member_id bigint, is_current boolean, join_date date, exit_date date,
 id bigserial, created_at timestamp DEFAULT '2020-01-01', updated_by text, member_role text DEFAULT 'member', membership_number text);
 CREATE TEMP TABLE access_audit_log(table_name text,record_id bigint,operation text,occurred_at timestamptz,before jsonb,after jsonb);
	INSERT INTO group_member VALUES (1, 42, TRUE, '2020-01-01', NULL);
	CREATE TABLE organisation_unit_hierrachy (id bigint, parent_id bigint, hierarchy_level int, is_current boolean, status text);
	CREATE TABLE user_organization (user_id bigint, organisation_unit_id bigint, status text, effective_from date, effective_to date);
	INSERT INTO organisation_unit_hierrachy VALUES (1, NULL, 6, TRUE, 'ACTIVE');
	INSERT INTO user_organization VALUES (1, 1, 'ACTIVE', '2020-01-01', NULL);
	INSERT INTO "group" VALUES (1, 1, TRUE);
	INSERT INTO scheme VALUES (1, 1, TRUE, 'active', TRUE);
	INSERT INTO policy VALUES (1, 1, '2020-01-01', NULL, TRUE, 'active');
	ALTER TABLE policy ADD COLUMN name text DEFAULT 'Community package';
	ALTER TABLE organisation_unit_hierrachy ADD COLUMN org_unit_name text DEFAULT 'Test facility';
	ALTER TABLE "group" ADD COLUMN uuid uuid DEFAULT '00000000-0000-0000-0000-000000000001',
		ADD COLUMN group_number text DEFAULT 'G-1', ADD COLUMN group_name text DEFAULT 'Test group',
		ADD COLUMN group_type_id bigint DEFAULT 1, ADD COLUMN registration_date date,
		ADD COLUMN registration_number text, ADD COLUMN phone_number text, ADD COLUMN email text,
		ADD COLUMN status text DEFAULT 'active', ADD COLUMN created_at timestamptz DEFAULT now(),
		ADD COLUMN created_by text DEFAULT 'test', ADD COLUMN updated_at timestamptz DEFAULT now(),
		ADD COLUMN updated_by text, ADD COLUMN total_members bigint, ADD COLUMN male_members bigint,
		ADD COLUMN female_members bigint, ADD COLUMN facility_group_sequence bigint;
	CREATE TABLE group_address (id bigint, group_id bigint, country text, sub_region text, district text,
		county text, subcounty text, parish text, village text, is_primary boolean, effective_start_date date);
	`)
	up, err := os.ReadFile("../../migrations/20261210000001_group_enrollment.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(up))
	frequencies, err := os.ReadFile("../../migrations/20261210000002_group_payment_frequencies.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(frequencies))
	startDateLimit, err := os.ReadFile("../../migrations/20261210000003_group_enrollment_start_date.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(startDateLimit))
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	enrollment, err := insertGroupEnrollment(ctx, tx, 1, 1, "test", &model.GroupEnrollment{
		PolicyID: 1, StartDate: "2020-01-01", EndDate: "2020-12-31",
		Copayments: []model.GroupCopayment{{ServiceType: "IPD", Amount: "10000"}, {ServiceType: "OPD", Amount: "0"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `UPDATE group_enrollment
		SET start_date = (CURRENT_TIMESTAMP AT TIME ZONE 'Africa/Kampala')::date + 1,
			end_date = (CURRENT_TIMESTAMP AT TIME ZONE 'Africa/Kampala')::date + 2
		WHERE id = $1`, enrollment.ID)
	var constraintError *pgconn.PgError
	if !errors.As(err, &constraintError) || constraintError.ConstraintName != "group_enrollment_start_date_not_future" {
		t.Fatalf("expected the database to reject a future start date: %v", err)
	}
	futureTx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer futureTx.Rollback(ctx)
	_, err = insertGroupEnrollment(ctx, futureTx, 1, 1, "test", &model.GroupEnrollment{
		PolicyID: 1, StartDate: "2099-01-01", EndDate: "2099-12-31",
	})
	if !errors.Is(err, ErrGroupEnrollmentFutureStart) {
		t.Fatalf("expected the API error for a future start date: %v", err)
	}
	if err := futureTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	repo := NewGroupRepository(db)
	listedEnrollment := func() *model.GroupEnrollment {
		t.Helper()
		groups, _, err := repo.List(ctx, 1, model.ListQuery{Page: 1, PageSize: 10})
		if err != nil || len(groups) != 1 || groups[0].Enrollment == nil {
			t.Fatalf("list group enrollment: %#v, %v", groups, err)
		}
		return groups[0].Enrollment
	}
	if listed := listedEnrollment(); listed.AmountPaid != "" || listed.PaidAsOf != "" {
		t.Fatalf("expected no paid amount or date without an invoice, got %#v", listed)
	}
	inline := &model.GroupEnrollment{
		PolicyID: 1, StartDate: "2021-01-31", EndDate: "2022-01-30",
		Premium: &model.GroupEnrollmentPremium{
			PaymentFrequency: "MONTHLY", QuotedAmount: "300000.00", PaymentType: "PARTIAL",
			InitialPayment: &model.GroupPremiumPayment{
				ReceiptNumber: "inline-receipt", PaymentDate: "2021-01-31", PaymentMethod: "CASH", AmountReceived: "75000.01",
			},
		},
	}
	registerInline := func() (*model.GroupEnrollment, error) {
		t.Helper()
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		created, err := insertGroupEnrollment(ctx, tx, 1, 1, "test", inline)
		if err != nil {
			return nil, err
		}
		return created, tx.Commit(ctx)
	}
	if _, err := registerInline(); !errors.Is(err, ErrGroupPremiumChanged) {
		t.Fatalf("stale quote: %v", err)
	}
	inline.Premium.QuotedAmount = "300000.01"
	inline.Premium.InitialPayment.AmountReceived = "300001.00"
	if _, err := registerInline(); !errors.Is(err, ErrGroupPremiumConflict) {
		t.Fatalf("overpayment: %v", err)
	}
	inline.Premium.InitialPayment.AmountReceived = "75000.01"
	if err := inline.Validate(); err != nil {
		t.Fatal(err)
	}
	inline.Premium.PaymentType = "FULL"
	if err := inline.Validate(); err == nil {
		t.Fatal("accepted a partial amount as a full payment")
	}
	inline.Premium.PaymentType = "PARTIAL"
	created, err := registerInline()
	if err != nil {
		t.Fatal(err)
	}
	got, err := repo.GroupPremium(ctx, 1, created.ID)
	if err != nil || got == nil || created.Premium != nil || len(got.Installments) != 12 || got.TotalPremium != "300000.01" || got.InitialPaymentType != "PARTIAL" ||
		got.Installments[0].AmountPaid != "25000.01" || got.Installments[1].DueDate != "2021-02-28" {
		t.Fatalf("inline enrollment premium: %#v, %v", got, err)
	}
	if got.InitialPayment == nil || *got.InitialPayment != *inline.Premium.InitialPayment {
		t.Fatalf("initial payment: got %#v, want %#v", got.InitialPayment, inline.Premium.InitialPayment)
	}
	var today string
	if err := db.QueryRow(ctx, "SELECT CURRENT_DATE::text").Scan(&today); err != nil {
		t.Fatal(err)
	}
	if listed := listedEnrollment(); listed.ID != created.ID || listed.AmountPaid != "75000.01" || listed.PaidAsOf != today {
		t.Fatalf("expected all initial payment allocations as of today, got %#v", listed)
	}
	if schedule, err := repo.GroupPremium(ctx, 1, enrollment.ID); err != nil || schedule != nil {
		t.Fatalf("expected no invoice yet, got %#v, %v", schedule, err)
	}
	schedule := model.GroupPremiumSchedule{
		PaymentFrequency: "QUARTERLY", TotalPremium: "300000",
		Installments: []model.GroupPremiumInstallment{
			{DueDate: "2020-01-01", AmountDue: "100000"},
			{DueDate: "2020-04-01", AmountDue: "100000"},
			{DueDate: "2020-07-01", AmountDue: "100000"},
		},
	}
	if err := schedule.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateGroupPremium(ctx, 1, enrollment.ID, "test", schedule); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GroupPremium(ctx, 2, enrollment.ID); !errors.Is(err, ErrGroupEnrollmentNotFound) {
		t.Fatalf("out-of-scope read: %v", err)
	}
	paid := func(receipt, date string, amount json.Number) error {
		return repo.PayGroupPremium(ctx, 1, enrollment.ID, "test", model.GroupPremiumPayment{
			ReceiptNumber: receipt, PaymentDate: date, AmountReceived: amount, PaymentMethod: "CASH",
		})
	}
	covers := func(date string, want bool) {
		t.Helper()
		var covered bool
		err := db.QueryRow(ctx, "SELECT group_premium_covers($1, $2::text::date)", enrollment.ID, date).Scan(&covered)
		if err != nil || covered != want {
			t.Fatalf("coverage on %s = %t, want %t, error %v", date, covered, want, err)
		}
	}
	if err := paid("partial-1", "2020-01-01", "40000"); err != nil {
		t.Fatal(err)
	}
	covers("2020-01-02", false)
	if err := paid("partial-1", "2020-01-01", "40000"); !errors.Is(err, ErrGroupPremiumConflict) {
		t.Fatalf("duplicate receipt: %v", err)
	}
	if err := paid("partial-2", "2020-01-02", "60000"); err != nil {
		t.Fatal(err)
	}
	covers("2020-01-01", false)
	covers("2020-01-02", true)
	covers("2020-04-01", false)
	t.Run("direct membership takes priority while current", func(t *testing.T) {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `INSERT INTO "group"(id,organisation_unit_id,is_current) VALUES(2,1,TRUE);
			INSERT INTO group_member VALUES(2,45,TRUE,'2020-01-03','2020-01-04')`); err != nil {
			t.Fatal(err)
		}
		for date, want := range map[string]int{"2020-01-02": 42, "2020-01-03": 45, "2020-01-05": 42} {
			var owner int
			if err := tx.QueryRow(ctx, "SELECT "+GroupMemberSourceSQL("45", "$1::text::date"), date).Scan(&owner); err != nil || owner != want {
				t.Fatalf("membership source on %s: got %d want %d, err %v", date, owner, want, err)
			}
		}
	})
	t.Run("principal changes group after dependant registration", func(t *testing.T) {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `
			INSERT INTO "group"(id,organisation_unit_id,is_current) VALUES(2,1,TRUE);
			INSERT INTO group_member(group_id,member_id,is_current,join_date) VALUES (1,44,TRUE,'2020-01-01');
			UPDATE group_member SET group_id=2 WHERE member_id=42;
			INSERT INTO access_audit_log SELECT 'group_member',id,'UPDATE','2020-01-03','{"group_id":1}','{"group_id":2}'
				FROM group_member WHERE member_id=42`); err != nil {
			t.Fatal(err)
		}
		check := func(want int) {
			t.Helper()
			var got int
			if err := tx.QueryRow(ctx, "SELECT group_id FROM group_member WHERE member_id="+GroupMemberSourceSQL("44", "DATE '2020-01-05'")).Scan(&got); err != nil || got != want {
				t.Fatalf("group = %d, want %d, err %v", got, want, err)
			}
		}
		check(2)
		if _, err := tx.Exec(ctx, "UPDATE group_member SET updated_by='staff' WHERE member_id=44"); err != nil {
			t.Fatal(err)
		}
		check(1)
	})
	t.Run("copayment for a member assigned after enrollment", func(t *testing.T) {
		for _, tc := range []struct {
			date, kind           string
			member, policy, want int
		}{
			{"2020-01-02", "IPD", 42, 1, 10000},
			{"2020-01-02", "IPD", 44, 1, 10000},
			{"2020-01-02", "OPD", 44, 1, 0},
			{"2020-01-02", "OPD", 42, 1, 0},
			{"2020-01-02", "IPD", 42, 2, -1},
			{"2020-01-02", "IPD", 43, 1, -1},
			{"2020-04-01", "IPD", 42, 1, -1},
		} {
			var got int
			err := db.QueryRow(ctx, `SELECT COALESCE(c.copayment_amount,-1)
				FROM (SELECT $1::bigint member_id, $2::bigint policy_id, NULL::bigint group_enrollment_id) policy_member
				LEFT JOIN group_enrollment_copayment c ON c.group_enrollment_id = `+copaymentEnrollmentSQL("$3::text::date")+`
				AND c.service_type=$4`, tc.member, tc.policy, tc.date, tc.kind).Scan(&got)
			if err != nil || got != tc.want {
				t.Errorf("%+v: got %d, err %v", tc, got, err)
			}
		}
	})
	if err := paid("remainder", "2020-04-01", "200000.01"); !errors.Is(err, ErrGroupPremiumConflict) {
		t.Fatalf("overpayment: %v", err)
	}
	if err := paid("remainder", "2020-04-01", "200000"); err != nil {
		t.Fatal(err)
	}
	covers("2020-12-31", true)
	coverageTx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer coverageTx.Rollback(ctx)
	start, _ := time.Parse(time.DateOnly, "2020-01-02")
	end, _ := time.Parse(time.DateOnly, "2020-12-31")
	member := &model.PolicyMember{
		GroupEnrollmentID: &enrollment.ID, EnrollmentUserID: 1, PolicyID: 1, MemberID: 42,
		EffectiveDate: start, ExpiryDate: &end,
	}
	if err := validateGroupCoverage(ctx, coverageTx, member, false); err != nil {
		t.Fatal(err)
	}
	_, err = coverageTx.Exec(ctx, "UPDATE policy_member SET group_enrollment_id=$1 WHERE id=1", enrollment.ID)
	if err != nil {
		t.Fatal(err)
	}
	principalID := int64(1)
	member.MemberID, member.PrincipalPolicyMemberID = 44, &principalID
	if err := validateGroupCoverage(ctx, coverageTx, member, false); err != nil {
		t.Fatalf("dependant should inherit group coverage: %v", err)
	}
	member.PrincipalPolicyMemberID = nil
	member.MemberID = 43
	if err := validateGroupCoverage(ctx, coverageTx, member, false); !errors.Is(err, ErrInvalidGroupCoverage) {
		t.Fatalf("nonmember enrollment: %v", err)
	}
	if err := coverageTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	read, err := repo.GroupPremium(ctx, 1, enrollment.ID)
	if err != nil || len(read.Installments) != 3 || read.Installments[2].AmountPaid.String() != "100000.00" {
		t.Fatalf("installment balances: %#v, %v", read, err)
	}
	down, err := os.ReadFile("../../migrations/20261210000001_group_enrollment.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(down))
}

func TestQuarterlyGroupPremiumSchedule(t *testing.T) {
	schedule := model.GroupPremiumSchedule{PaymentFrequency: "QUARTERLY", TotalPremium: "2.01",
		Installments: []model.GroupPremiumInstallment{
			{DueDate: "2026-01-31", AmountDue: "1.01"},
			{DueDate: "2026-04-30", AmountDue: "1.00"},
		},
	}
	if err := schedule.Validate(); err != nil {
		t.Fatal(err)
	}
	schedule.Installments[1].DueDate = "2026-05-01"
	if err := schedule.Validate(); err == nil {
		t.Fatal("expected invalid quarterly due date")
	}
}
