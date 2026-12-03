package repository_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test: all fixtures are temporary and rolled back.
func TestOnlyPaidEnrolmentsGiveCover(t *testing.T) {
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
	// Principals: 10 paid (dependant 11), 20 unpaid (dependant 21), 30 with no
	// invoice (enrolled before payments), 40 paid then a partly paid renewal,
	// 50 waived.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE member(id bigint PRIMARY KEY,number text,first_name text,last_name text,status text DEFAULT 'active',is_current boolean DEFAULT TRUE,deceased boolean DEFAULT FALSE);
 CREATE TEMP TABLE scheme(id bigint PRIMARY KEY,is_current boolean DEFAULT TRUE,organisation_unit_id bigint);
 CREATE TEMP TABLE policy(id bigint PRIMARY KEY,policy_code text,name text,scheme_id bigint,effective_date date,expiry_date date,status text DEFAULT 'active',is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE service(LIKE public.service INCLUDING ALL);
 CREATE TEMP TABLE policy_service(LIKE public.policy_service INCLUDING ALL);
 CREATE TEMP TABLE policy_member(LIKE public.policy_member INCLUDING ALL);
 CREATE TEMP TABLE service_encounter(id bigint,policy_member_id bigint,encounter_date date,status text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE premium_invoice(id bigint PRIMARY KEY,principal_policy_member_id bigint,billing_period_start date,status text);
 INSERT INTO member(id,number) VALUES(1,'PAID-P'),(2,'PAID-D'),(3,'UNPAID-P'),(4,'UNPAID-D'),(5,'LEGACY'),(6,'RENEWAL'),(7,'WAIVED');
 INSERT INTO scheme(id,organisation_unit_id) VALUES(1,1);
 INSERT INTO policy VALUES(1,'PKG','Package',1,'2026-01-01',NULL,'active',TRUE);
 INSERT INTO service(id,service_code,service_type,service_name,status) OVERRIDING SYSTEM VALUE VALUES(1,'OPD','OUTPATIENT','Outpatient','active');
 INSERT INTO policy_service(id,policy_id,service_id,coverage_percentage,waiting_period_days,status,created_by) OVERRIDING SYSTEM VALUE VALUES(1,1,1,100,0,'active','test');
 INSERT INTO policy_member(id,member_id,is_principal,principal_policy_member_id,relationship_type,effective_date,status,policy_id,created_by) OVERRIDING SYSTEM VALUE VALUES
  (10,1,TRUE,NULL,NULL,'2026-01-01','active',1,'test'),(11,2,FALSE,10,1,'2026-01-01','active',1,'test'),
  (20,3,TRUE,NULL,NULL,'2026-01-01','active',1,'test'),(21,4,FALSE,20,1,'2026-01-01','active',1,'test'),
  (30,5,TRUE,NULL,NULL,'2026-01-01','active',1,'test'),(40,6,TRUE,NULL,NULL,'2026-01-01','active',1,'test'),
  (50,7,TRUE,NULL,NULL,'2026-01-01','active',1,'test');
 INSERT INTO premium_invoice VALUES(1,10,'2026-01-01','PAID'),(2,20,'2026-01-01','UNPAID'),
  (3,40,'2026-01-01','PAID'),(4,40,'2026-07-01','PARTIALLY_PAID'),(5,50,'2026-01-01','WAIVED');`); err != nil {
		t.Fatal(err)
	}
	eligibility := repository.NewEligibilityRepository(tx)
	asOf := time.Now().UTC().Truncate(24 * time.Hour)
	for _, tc := range []struct {
		number   string
		eligible bool
		reason   string
	}{
		{"PAID-P", true, "ELIGIBLE"},
		{"PAID-D", true, "ELIGIBLE"},
		{"UNPAID-P", false, "PREMIUM_UNPAID"},
		{"UNPAID-D", false, "PREMIUM_UNPAID"},
		{"LEGACY", true, "ELIGIBLE"},
		{"RENEWAL", false, "PREMIUM_UNPAID"},
		{"WAIVED", true, "ELIGIBLE"},
	} {
		result, err := eligibility.Determine(ctx, tc.number, asOf)
		if err != nil {
			t.Fatalf("%s: %v", tc.number, err)
		}
		if result.Eligible != tc.eligible || result.Reason != tc.reason {
			t.Fatalf("%s: eligible=%v reason=%s, want %v %s", tc.number, result.Eligible, result.Reason, tc.eligible, tc.reason)
		}
		if tc.eligible && (len(result.Policies) != 1 || len(result.Policies[0].Services) != 1) {
			t.Fatalf("%s: covered member should see the package and its service: %+v", tc.number, result.Policies)
		}
		if !tc.eligible && len(result.Policies) != 0 {
			t.Fatalf("%s: unpaid member must not see packages: %+v", tc.number, result.Policies)
		}
	}

	// An encounter cannot be started under an unpaid enrolment.
	encounters := repository.NewEncounterRepository(tx)
	start := func(number string) error {
		_, err := encounters.Start(ctx, &model.StartEncounter{MemberNumber: number, PolicyID: 1, EncounterType: "OUTPATIENT", CreatedBy: "test"})
		return err
	}
	if err := start("UNPAID-D"); !errors.Is(err, repository.ErrPremiumUnpaid) {
		t.Fatalf("unpaid dependant: %v, want ErrPremiumUnpaid", err)
	}
	// A paid enrolment gets past the payment check (this fixture has no
	// provider, so it stops there).
	if err := start("PAID-D"); errors.Is(err, repository.ErrPremiumUnpaid) || errors.Is(err, repository.ErrNoActivePolicyEnrollment) {
		t.Fatalf("paid dependant stopped at the enrolment check: %v", err)
	}
}
