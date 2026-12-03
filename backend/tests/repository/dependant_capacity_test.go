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
func TestDependantEnrolmentsFitPrincipalCover(t *testing.T) {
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
	// Principal 100 covers 2 dependants, principal 200 covers none but already
	// has a dependant enrolled before this rule (as in the seed data).
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE member(id bigint PRIMARY KEY,number text,updated_by text,updated_at timestamp,is_current boolean DEFAULT TRUE,status text DEFAULT 'active',deceased boolean DEFAULT FALSE);
 CREATE TEMP TABLE scheme(id bigint PRIMARY KEY,scheme_code text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy(id bigint PRIMARY KEY,scheme_id bigint,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE relationship_type(id bigint,code text,description text);
 CREATE TEMP TABLE policy_member(LIKE public.policy_member INCLUDING ALL);
 INSERT INTO member(id) SELECT generate_series(1,20);
 INSERT INTO scheme VALUES(1,'CAP'); INSERT INTO policy VALUES(1,1);
 INSERT INTO relationship_type VALUES(1,'CHILD','Child');
 INSERT INTO policy_member(id,member_id,is_principal,effective_date,status,policy_id,created_by,dependants_covered) OVERRIDING SYSTEM VALUE VALUES
  (100,1,TRUE,'2026-01-01','active',1,'test',2),
  (200,2,TRUE,'2026-01-01','active',1,'test',0);
 INSERT INTO policy_member(id,member_id,is_principal,principal_policy_member_id,relationship_type,effective_date,status,policy_id,created_by) OVERRIDING SYSTEM VALUE VALUES
  (201,3,FALSE,200,1,'2026-01-01','active',1,'test'),
  -- Inactive and expired dependants do not use a place.
  (101,4,FALSE,100,1,'2026-01-01','inactive',1,'test');
 INSERT INTO policy_member(id,member_id,is_principal,principal_policy_member_id,relationship_type,effective_date,expiry_date,status,policy_id,created_by) OVERRIDING SYSTEM VALUE VALUES
  (102,5,FALSE,100,1,'2025-01-01','2025-12-31','active',1,'test');`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewPolicyMemberRepository(tx)
	relationship := int64(1)
	date := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	enrollDependant := func(member, principal int64, status string) (*model.PolicyMember, error) {
		return repo.Enroll(ctx, &model.PolicyMember{MemberID: member, PolicyID: 1, PrincipalPolicyMemberID: &principal, RelationshipType: &relationship, EffectiveDate: date, Status: status, CreatedBy: "test"})
	}
	update := func(id, principal int64, status string) error {
		_, err := repo.Update(ctx, &model.PolicyMember{ID: id, PolicyID: 1, PrincipalPolicyMemberID: &principal, RelationshipType: &relationship, EffectiveDate: date, Status: status}, "test")
		return err
	}

	// Two places: the inactive and expired dependants don't count.
	first, err := enrollDependant(10, 100, "active")
	if err != nil {
		t.Fatalf("first dependant: %v", err)
	}
	if _, err := enrollDependant(11, 100, "ACTIVE"); err != nil {
		t.Fatalf("second dependant: %v", err)
	}
	if _, err := enrollDependant(12, 100, "active"); !errors.Is(err, repository.ErrDependantLimitReached) {
		t.Fatalf("third dependant: %v, want ErrDependantLimitReached", err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM policy_member WHERE member_id=12`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rejected dependant left %d enrolments (%v)", count, err)
	}
	// An inactive enrolment does not take a place, but activating it does.
	pending, err := enrollDependant(13, 100, "inactive")
	if err != nil {
		t.Fatalf("inactive dependant: %v", err)
	}
	if err := update(pending.ID, 100, "active"); !errors.Is(err, repository.ErrDependantLimitReached) {
		t.Fatalf("activating over the limit: %v", err)
	}
	if err := update(101, 100, "active"); !errors.Is(err, repository.ErrDependantLimitReached) {
		t.Fatalf("reactivating over the limit: %v", err)
	}
	// A dependant already using a place can still be edited.
	if err := update(first.ID, 100, "active"); err != nil {
		t.Fatalf("editing a counted dependant: %v", err)
	}
	// Existing over-limit dependants keep their place and can be edited, but
	// the principal cannot take more.
	if err := update(201, 200, "active"); err != nil {
		t.Fatalf("editing an existing over-limit dependant: %v", err)
	}
	if _, err := enrollDependant(14, 200, "active"); !errors.Is(err, repository.ErrDependantLimitReached) {
		t.Fatalf("new dependant of a principal covering none: %v", err)
	}
	// Moving a dependant to a full principal is refused.
	if err := update(first.ID, 200, "active"); !errors.Is(err, repository.ErrDependantLimitReached) {
		t.Fatalf("moving to a full principal: %v", err)
	}
	// Deactivating one frees its place.
	if err := update(first.ID, 100, "inactive"); err != nil {
		t.Fatalf("deactivating: %v", err)
	}
	if err := update(pending.ID, 100, "active"); err != nil {
		t.Fatalf("activating into a freed place: %v", err)
	}
	// Task 61: an update keeps the stored start date, whatever is sent, and
	// checks the expiry date against it.
	if _, err := repo.Update(ctx, &model.PolicyMember{ID: 201, PolicyID: 1, PrincipalPolicyMemberID: ptrInt64(200), RelationshipType: &relationship, EffectiveDate: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), Status: "active"}, "test"); err != nil {
		t.Fatalf("update: %v", err)
	}
	var start string
	if err := tx.QueryRow(ctx, `SELECT effective_date::text FROM policy_member WHERE id=201`).Scan(&start); err != nil || start != "2026-01-01" {
		t.Fatalf("start date = %q (%v), want it unchanged at 2026-01-01", start, err)
	}
	beforeStart := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)
	if _, err := repo.Update(ctx, &model.PolicyMember{ID: 201, PolicyID: 1, PrincipalPolicyMemberID: ptrInt64(200), RelationshipType: &relationship, ExpiryDate: &beforeStart, Status: "active"}, "test"); !errors.Is(err, repository.ErrExpiryBeforeEnrolmentStart) {
		t.Fatalf("expiry before the stored start: %v", err)
	}
}

func ptrInt64(value int64) *int64 { return &value }
