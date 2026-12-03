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
func TestOnlyLivingActiveMembersCanBeEnrolled(t *testing.T) {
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
	// Principal enrolment 100 covers 5 dependants. Members: 1 principal,
	// 2 active, 3 inactive, 4 deceased, 5 soft-deleted, 6 pending.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE member(id bigint PRIMARY KEY,number text,updated_by text,updated_at timestamp,is_current boolean DEFAULT TRUE,status text DEFAULT 'active',deceased boolean DEFAULT FALSE);
 CREATE TEMP TABLE scheme(id bigint PRIMARY KEY,scheme_code text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy(id bigint PRIMARY KEY,scheme_id bigint,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE relationship_type(id bigint,code text,description text);
 CREATE TEMP TABLE policy_member(LIKE public.policy_member INCLUDING ALL);
 INSERT INTO member(id) VALUES(1),(2);
 INSERT INTO member(id,status) VALUES(3,'inactive'),(6,'pending');
 INSERT INTO member(id,status,deceased) VALUES(4,'inactive',TRUE);
 INSERT INTO member(id,is_current) VALUES(5,FALSE);
 INSERT INTO scheme VALUES(1,'MEM'); INSERT INTO policy VALUES(1,1);
 INSERT INTO relationship_type VALUES(1,'CHILD','Child');
 INSERT INTO policy_member(id,member_id,is_principal,effective_date,status,policy_id,created_by,dependants_covered) OVERRIDING SYSTEM VALUE VALUES
  (100,1,TRUE,'2026-01-01','active',1,'test',5);`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewPolicyMemberRepository(tx)
	principal, relationship := int64(100), int64(1)
	enrol := func(member int64) (*model.PolicyMember, error) {
		return repo.Enroll(ctx, &model.PolicyMember{MemberID: member, PolicyID: 1, PrincipalPolicyMemberID: &principal, RelationshipType: &relationship, EffectiveDate: time.Now().UTC().Truncate(24 * time.Hour), Status: "active", CreatedBy: "test"})
	}
	for _, tc := range []struct {
		member int64
		want   error
	}{
		{3, repository.ErrEnrolmentMemberInactive},
		{4, repository.ErrEnrolmentMemberDeceased},
		{5, repository.ErrMemberNotFound},
		{6, repository.ErrEnrolmentMemberInactive},
		{99, repository.ErrMemberNotFound},
	} {
		if _, err := enrol(tc.member); !errors.Is(err, tc.want) {
			t.Fatalf("member %d: %v, want %v", tc.member, err, tc.want)
		}
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM policy_member WHERE id <> 100`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rejected enrolments wrote %d rows (%v)", count, err)
	}
	enrolled, err := enrol(2)
	if err != nil {
		t.Fatalf("active member: %v", err)
	}

	// Once the member becomes inactive, the enrolment can be deactivated but
	// not set active again.
	if _, err := tx.Exec(ctx, `UPDATE member SET status='inactive' WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	update := func(status string) error {
		_, err := repo.Update(ctx, &model.PolicyMember{ID: enrolled.ID, PolicyID: 1, PrincipalPolicyMemberID: &principal, RelationshipType: &relationship, Status: status}, "test")
		return err
	}
	if err := update("active"); !errors.Is(err, repository.ErrEnrolmentMemberInactive) {
		t.Fatalf("keeping an inactive member's enrolment active: %v", err)
	}
	if err := update("inactive"); err != nil {
		t.Fatalf("deactivating the enrolment: %v", err)
	}
}
