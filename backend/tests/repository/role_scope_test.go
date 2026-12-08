package repository_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test: scope comes from role assignments, and only roles granting the route's privilege count.
func TestScopeFollowsRoleAssignments(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL to run PostgreSQL fixtures")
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
	// Country 1 > region 2 > facility 3, and region 4. User 7 is a clerk (MEMBER_VIEW) at region 2 and an
	// accountant (FINANCIAL_REPORT_VIEW) at region 4; an expired clerk assignment at 1 must not count.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,is_current boolean);
 CREATE TEMP TABLE privilege(id bigint,privilege_code text,status text);
 CREATE TEMP TABLE role(id bigint,is_current boolean, status text DEFAULT 'ACTIVE');
 CREATE TEMP TABLE role_privilege(role_id bigint,privilege_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 INSERT INTO organisation_unit_hierrachy VALUES(1,NULL,'ACTIVE',TRUE),(2,1,'ACTIVE',TRUE),(3,2,'ACTIVE',TRUE),(4,1,'ACTIVE',TRUE);
 INSERT INTO privilege VALUES(1,'MEMBER_VIEW','ACTIVE'),(2,'FINANCIAL_REPORT_VIEW','ACTIVE');
 INSERT INTO role VALUES(1,TRUE),(2,TRUE);
 INSERT INTO role_privilege VALUES(1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(2,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);
 INSERT INTO user_role VALUES(7,1,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(7,2,4,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
  (7,1,1,CURRENT_TIMESTAMP-INTERVAL '2 days',CURRENT_TIMESTAMP-INTERVAL '1 day');`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewOrganisationRepository(tx)
	cases := []struct {
		privileges []string
		unit       int64
		want       bool
	}{
		{nil, 3, true}, {nil, 4, true}, {nil, 1, false},
		{[]string{"MEMBER_VIEW"}, 3, true}, {[]string{"MEMBER_VIEW"}, 4, false},
		{[]string{"FINANCIAL_REPORT_VIEW"}, 4, true}, {[]string{"FINANCIAL_REPORT_VIEW"}, 3, false},
		{[]string{"CLAIM_VIEW"}, 3, false},
	}
	for _, c := range cases {
		got, err := repo.CanAccessUnit(model.WithScopePrivileges(ctx, c.privileges), 7, c.unit)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("privileges %v unit %d: got %v, want %v", c.privileges, c.unit, got, c.want)
		}
	}
}

// Opt-in PostgreSQL test: replaced roles keep their units, and a missing unit falls back to the primary unit.
func TestReplaceActiveRolesAtUnits(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL to run PostgreSQL fixtures")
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
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE "user"(id bigint,uuid uuid,is_current boolean,is_active boolean DEFAULT TRUE,status text DEFAULT 'active');
 CREATE TEMP TABLE role(id bigint,role_name text,is_current boolean,role_code text,min_level integer DEFAULT 1,max_level integer DEFAULT 7, status text DEFAULT 'ACTIVE');
 CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,org_unit_name text,hierarchy_level integer);
 CREATE TEMP TABLE user_organization(id bigint,user_id bigint,organisation_unit_id bigint,is_primary boolean,status text,effective_to date);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,
  effective_end_date timestamp,is_primary boolean,assigned_at timestamp,assigned_by text);
 INSERT INTO "user" VALUES(7,'0b4f2a2e-7a4e-4d6b-9c51-3f2a1b0c9d8e',TRUE);
 INSERT INTO role(id,role_name,is_current,min_level,max_level) VALUES(1,'Clerk',TRUE,3,7),(2,'Manager',TRUE,1,6),(3,'Receptionist',TRUE,6,7);
 INSERT INTO organisation_unit_hierrachy VALUES(4,'Facility A',6),(5,'Region B',2);
 INSERT INTO user_organization VALUES(1,7,4,TRUE,'ACTIVE',NULL);
 INSERT INTO user_role VALUES(7,1,4,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL,TRUE,CURRENT_TIMESTAMP,'seed');`); err != nil {
		t.Fatal(err)
	}
	var uuid pgtype.UUID
	_ = uuid.Scan("0b4f2a2e-7a4e-4d6b-9c51-3f2a1b0c9d8e")
	region := int64(5)
	roles := repository.NewRoleRepository(tx)
	if err := roles.ReplaceActive(ctx, uuid, []model.RoleAssignment{{RoleName: "Manager", OrganisationUnitID: &region}, {RoleName: "Clerk"}}, "admin"); err != nil {
		t.Fatal(err)
	}
	active, err := roles.ListActiveByUser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := active[7]
	if len(got) != 2 || got[0].RoleName != "Manager" || *got[0].OrganisationUnitID != 5 || got[0].OrganisationUnitName != "Region B" ||
		got[1].RoleName != "Clerk" || *got[1].OrganisationUnitID != 4 {
		t.Fatalf("active assignments %+v", got)
	}
	if unit, err := roles.PrimaryUnit(ctx, uuid); err != nil || unit == nil || *unit != 4 {
		t.Fatalf("primary unit %v, %v", unit, err)
	}
	// Task 44: a role newly given outside its level range is refused.
	if err := roles.ReplaceActive(ctx, uuid, []model.RoleAssignment{{RoleName: "Receptionist", OrganisationUnitID: &region}}, "admin"); !errors.Is(err, repository.ErrRoleLevel) {
		t.Fatalf("receptionist at a region: %v", err)
	}
	if err := roles.AssignPrimary(ctx, uuid, model.RoleAssignment{RoleName: "Receptionist", OrganisationUnitID: &region}, "admin"); !errors.Is(err, repository.ErrRoleLevel) {
		t.Fatalf("primary receptionist at a region: %v", err)
	}
	// An assignment the user already holds is kept even when the range later excludes it.
	if _, err := tx.Exec(ctx, `UPDATE role SET min_level = 7 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := roles.ReplaceActive(ctx, uuid, []model.RoleAssignment{{RoleName: "Manager", OrganisationUnitID: &region}, {RoleName: "Clerk"}}, "admin"); err != nil {
		t.Fatalf("keeping a held assignment: %v", err)
	}
	if err := roles.ReplaceActive(ctx, uuid, []model.RoleAssignment{{RoleName: "Clerk", OrganisationUnitID: &region}}, "admin"); !errors.Is(err, repository.ErrRoleLevel) {
		t.Fatalf("clerk newly at a region: %v", err)
	}
}

// Opt-in PostgreSQL test: a role can be granted only by someone holding all its privileges at that unit or above.
func TestCanGrantRole(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL to run PostgreSQL fixtures")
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
	// Region 2 > facility 3. User 7 is an HF administrator (USER_ROLE_ASSIGN, MEMBER_VIEW) at region 2.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint);
 CREATE TEMP TABLE privilege(id bigint,status text);
 CREATE TEMP TABLE role(id bigint,role_name text,is_current boolean, status text DEFAULT 'ACTIVE');
 CREATE TEMP TABLE role_privilege(role_id bigint,privilege_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 INSERT INTO organisation_unit_hierrachy VALUES(1,NULL),(2,1),(3,2),(4,1);
 INSERT INTO privilege VALUES(1,'ACTIVE'),(2,'ACTIVE'),(3,'ACTIVE');
 INSERT INTO role VALUES(1,'HF Administrator',TRUE),(2,'Receptionist',TRUE),(3,'Clerk',TRUE);
 INSERT INTO role_privilege VALUES(1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(1,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
  (2,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(3,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(3,3,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);
 INSERT INTO user_role VALUES(7,1,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);`); err != nil {
		t.Fatal(err)
	}
	roles := repository.NewRoleRepository(tx)
	for _, c := range []struct {
		role string
		unit int64
		want bool
	}{
		{"Receptionist", 3, true}, {"Receptionist", 2, true}, {"HF Administrator", 3, true},
		{"Receptionist", 4, false}, {"Receptionist", 1, false}, {"Clerk", 3, false},
	} {
		got, err := roles.CanGrantRole(ctx, 7, c.role, c.unit)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("grant %s at %d: got %v, want %v", c.role, c.unit, got, c.want)
		}
	}
}

// Opt-in PostgreSQL test: an admin may change a user only if they hold all of that user's privileges where the user holds them.
func TestCanManageUser(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL to run PostgreSQL fixtures")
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
	// National 1 > district 2 > facility 3; district 4 is a sibling. User 7 is an HF administrator
	// (privileges 1, 2) at district 2. Targets: 10 receptionist at facility 3, 11 HF administrator at
	// facility 3, 12 national administrator (1, 2, 3) at 1, 13 receptionist at district 4,
	// 14 clerk (2, 3) at facility 3, 15 with no roles, 16 receptionist whose assignment has ended.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint);
 CREATE TEMP TABLE "user"(id bigint,uuid uuid,is_current boolean);
 CREATE TEMP TABLE privilege(id bigint,status text);
 CREATE TEMP TABLE role(id bigint,role_name text,is_current boolean, status text DEFAULT 'ACTIVE');
 CREATE TEMP TABLE role_privilege(role_id bigint,privilege_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 INSERT INTO organisation_unit_hierrachy VALUES(1,NULL),(2,1),(3,2),(4,1);
 INSERT INTO "user" SELECT id, ('00000000-0000-0000-0000-0000000000' || id)::uuid, TRUE FROM generate_series(10,16) id;
 INSERT INTO privilege VALUES(1,'ACTIVE'),(2,'ACTIVE'),(3,'ACTIVE');
 INSERT INTO role VALUES(1,'HF Administrator',TRUE),(2,'Receptionist',TRUE),(3,'Clerk',TRUE),(4,'National Administrator',TRUE);
 INSERT INTO role_privilege SELECT role_id, privilege_id, CURRENT_TIMESTAMP-INTERVAL '1 day', NULL FROM (VALUES (1,1),(1,2),(2,2),(3,2),(3,3),(4,1),(4,2),(4,3)) grant_row(role_id, privilege_id);
 INSERT INTO user_role VALUES(7,1,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
  (10,2,3,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(11,1,3,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
  (12,4,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(13,2,4,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
  (14,3,3,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(16,2,4,CURRENT_TIMESTAMP-INTERVAL '2 days',CURRENT_TIMESTAMP-INTERVAL '1 day');`); err != nil {
		t.Fatal(err)
	}
	roles := repository.NewRoleRepository(tx)
	for target, want := range map[int]bool{10: true, 11: true, 12: false, 13: false, 14: false, 15: true, 16: true} {
		var uuid pgtype.UUID
		if err := uuid.Scan(fmt.Sprintf("00000000-0000-0000-0000-0000000000%d", target)); err != nil {
			t.Fatal(err)
		}
		got, err := roles.CanManageUser(ctx, 7, uuid)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("manage user %d: got %v, want %v", target, got, want)
		}
	}
}

// Opt-in PostgreSQL test of the write policy (Task 45): writes flow down the tree like reads,
// but only through a role that grants the write privilege.
func TestWritesFlowDownThroughTheWritePrivilege(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL to run PostgreSQL fixtures")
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
	// Country 1 > regions 2, 4 > facilities 3 (under 2), 5 (under 4).
	// User 7: viewer (MEMBER_VIEW) at region 2. User 8: editor (MEMBER_VIEW, MEMBER_UPDATE) at region 4.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,is_current boolean);
 CREATE TEMP TABLE privilege(id bigint,privilege_code text,status text);
 CREATE TEMP TABLE role(id bigint,is_current boolean, status text DEFAULT 'ACTIVE');
 CREATE TEMP TABLE role_privilege(role_id bigint,privilege_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 INSERT INTO organisation_unit_hierrachy VALUES(1,NULL,'ACTIVE',TRUE),(2,1,'ACTIVE',TRUE),(3,2,'ACTIVE',TRUE),(4,1,'ACTIVE',TRUE),(5,4,'ACTIVE',TRUE);
 INSERT INTO privilege VALUES(1,'MEMBER_VIEW','ACTIVE'),(2,'MEMBER_UPDATE','ACTIVE');
 INSERT INTO role VALUES(1,TRUE),(2,TRUE);
 INSERT INTO role_privilege VALUES(1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(2,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(2,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);
 INSERT INTO user_role VALUES(7,1,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(8,2,4,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewOrganisationRepository(tx)
	for _, c := range []struct {
		name      string
		user      int64
		privilege string
		unit      int64
		want      bool
	}{
		{"viewer reads below their region", 7, "MEMBER_VIEW", 3, true},
		{"viewer cannot write anywhere", 7, "MEMBER_UPDATE", 3, false},
		{"viewer cannot write at their own unit", 7, "MEMBER_UPDATE", 2, false},
		{"editor writes at their region", 8, "MEMBER_UPDATE", 4, true},
		{"editor writes at facilities below", 8, "MEMBER_UPDATE", 5, true},
		{"editor cannot write in another region", 8, "MEMBER_UPDATE", 3, false},
	} {
		got, err := repo.CanAccessUnit(model.WithScopePrivileges(ctx, []string{c.privilege}), c.user, c.unit)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
