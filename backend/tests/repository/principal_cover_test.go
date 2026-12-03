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
func TestDependantCoverFitsWithinPrincipal(t *testing.T) {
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
	// Principal enrolments: 100 active until 2099-06-30, 200 inactive,
	// 300 expired yesterday, 400 active with no end date.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE member(id bigint PRIMARY KEY,number text,updated_by text,updated_at timestamp,is_current boolean DEFAULT TRUE,status text DEFAULT 'active',deceased boolean DEFAULT FALSE);
 CREATE TEMP TABLE scheme(id bigint PRIMARY KEY,scheme_code text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy(id bigint PRIMARY KEY,scheme_id bigint,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE relationship_type(id bigint,code text,description text);
 CREATE TEMP TABLE policy_member(LIKE public.policy_member INCLUDING ALL);
 INSERT INTO member(id) SELECT generate_series(1,20);
 INSERT INTO scheme VALUES(1,'COV'); INSERT INTO policy VALUES(1,1);
 INSERT INTO relationship_type VALUES(1,'CHILD','Child');
 INSERT INTO policy_member(id,member_id,is_principal,effective_date,expiry_date,status,policy_id,created_by,dependants_covered) OVERRIDING SYSTEM VALUE VALUES
  (100,1,TRUE,'2026-01-01','2099-06-30','active',1,'test',9),
  (200,2,TRUE,'2026-01-01',NULL,'inactive',1,'test',9),
  (300,3,TRUE,'2026-01-01',CURRENT_DATE - 1,'active',1,'test',9),
  (400,4,TRUE,'2026-01-01',NULL,'active',1,'test',9);`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewPolicyMemberRepository(tx)
	relationship := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	date := func(value string) *time.Time {
		parsed, _ := time.Parse(time.DateOnly, value)
		return &parsed
	}
	enrol := func(member, principal int64, status string, expiry *time.Time) (*model.PolicyMember, error) {
		return repo.Enroll(ctx, &model.PolicyMember{MemberID: member, PolicyID: 1, PrincipalPolicyMemberID: &principal, RelationshipType: &relationship, EffectiveDate: today, ExpiryDate: expiry, Status: status, CreatedBy: "test"})
	}

	// With no expiry given, the dependant's cover ends with the principal's.
	capped, err := enrol(10, 100, "active", nil)
	if err != nil {
		t.Fatal(err)
	}
	if capped.ExpiryDate == nil || capped.ExpiryDate.Format(time.DateOnly) != "2099-06-30" {
		t.Fatalf("expiry = %v, want the principal's 2099-06-30", capped.ExpiryDate)
	}
	if _, err := enrol(11, 100, "active", date("2099-01-31")); err != nil {
		t.Fatalf("expiry before the principal's: %v", err)
	}
	if _, err := enrol(12, 100, "active", date("2099-07-01")); !errors.Is(err, repository.ErrDependantOutsidePrincipalCover) {
		t.Fatalf("expiry after the principal's: %v", err)
	}
	// A principal with no end date leaves the dependant's expiry as given.
	open, err := enrol(13, 400, "active", nil)
	if err != nil || open.ExpiryDate != nil {
		t.Fatalf("open principal: %v %v", open, err)
	}
	// An active dependant needs an active, unexpired principal.
	if _, err := enrol(14, 200, "active", nil); !errors.Is(err, repository.ErrPrincipalCoverInactive) {
		t.Fatalf("inactive principal: %v", err)
	}
	if _, err := enrol(15, 300, "active", nil); !errors.Is(err, repository.ErrPrincipalCoverExpired) {
		t.Fatalf("expired principal: %v", err)
	}
	// An inactive dependant enrolment can be recorded under them.
	pending, err := enrol(16, 200, "inactive", nil)
	if err != nil {
		t.Fatalf("inactive dependant of an inactive principal: %v", err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM policy_member WHERE member_id IN (12,14,15)`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rejected enrolments wrote %d rows (%v)", count, err)
	}

	// Updates apply the same rules against the stored start date.
	update := func(id, principal int64, status string, expiry *time.Time) error {
		_, err := repo.Update(ctx, &model.PolicyMember{ID: id, PolicyID: 1, PrincipalPolicyMemberID: &principal, RelationshipType: &relationship, ExpiryDate: expiry, Status: status}, "test")
		return err
	}
	if err := update(pending.ID, 200, "active", nil); !errors.Is(err, repository.ErrPrincipalCoverInactive) {
		t.Fatalf("activating under an inactive principal: %v", err)
	}
	if err := update(capped.ID, 100, "active", date("2099-12-31")); !errors.Is(err, repository.ErrDependantOutsidePrincipalCover) {
		t.Fatalf("extending past the principal: %v", err)
	}
	if err := update(pending.ID, 100, "active", nil); err != nil {
		t.Fatalf("moving to an active principal: %v", err)
	}
	var expiry string
	if err := tx.QueryRow(ctx, `SELECT expiry_date::text FROM policy_member WHERE id=$1`, pending.ID).Scan(&expiry); err != nil || expiry != "2099-06-30" {
		t.Fatalf("moved dependant's expiry = %q (%v), want the new principal's", expiry, err)
	}
}
