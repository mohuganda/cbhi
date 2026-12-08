package repository_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test on the real tables, rolled back: role and privilege management (Task 47).
func TestRoleManagement(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL")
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
	// Two IMIS administrators: one at the national root, one at a region.
	var national, regional int64
	for _, row := range []struct {
		name string
		id   *int64
		unit string
	}{
		{"role-test-national", &national, "(SELECT id FROM organisation_unit_hierrachy WHERE parent_id IS NULL ORDER BY id LIMIT 1)"},
		{"role-test-regional", &regional, "(SELECT id FROM organisation_unit_hierrachy WHERE hierarchy_level = 2 ORDER BY id LIMIT 1)"},
	} {
		if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES($1::text,'x',$1::text||'@example.com','active','test') RETURNING id`, row.name).Scan(row.id); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_role(user_id,role_id,organisation_unit_id,effective_start_date,is_primary,assigned_by)
 SELECT $1, id, `+row.unit+`, CURRENT_TIMESTAMP - interval '1 day', TRUE, 'test' FROM role WHERE role_code = 'IMIS_ADMINISTRATOR'`, *row.id); err != nil {
			t.Fatal(err)
		}
	}
	roles := repository.NewRoleRepository(tx)
	description := "Test role"
	created, err := roles.CreateRole(ctx, model.Role{RoleCode: "role_test", RoleName: "Role Test", Description: &description, MinLevel: 3, MaxLevel: 6}, "role-test-national")
	if err != nil || created.RoleCode != "ROLE_TEST" {
		t.Fatalf("create: %+v %v", created, err)
	}
	if _, err := roles.CreateRole(ctx, model.Role{RoleCode: "ROLE_TEST", RoleName: "Another", MinLevel: 1, MaxLevel: 7}, "x"); !errors.Is(err, repository.ErrDuplicateRole) {
		t.Fatalf("duplicate code: %v", err)
	}
	if _, err := roles.CreateRole(ctx, model.Role{RoleCode: "OTHER_TEST", RoleName: "role test", MinLevel: 1, MaxLevel: 7}, "x"); !errors.Is(err, repository.ErrDuplicateRole) {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := roles.UpdateRole(ctx, model.Role{ID: created.ID, RoleName: "Role Test", MinLevel: 5, MaxLevel: 4}, "x"); !errors.Is(err, repository.ErrInvalidRoleLevels) {
		t.Fatalf("invalid levels: %v", err)
	}
	if updated, err := roles.UpdateRole(ctx, model.Role{ID: created.ID, RoleName: "Role Tester", MinLevel: 2, MaxLevel: 7}, "x"); err != nil || updated.RoleCode != "ROLE_TEST" {
		t.Fatalf("update: %+v %v", updated, err)
	}

	ctxAs := authenticatedContext(t)
	for _, tc := range []struct {
		name  string
		actor int64
		codes []string
		want  error
	}{
		{"national actor grants privileges they hold", national, []string{"ROLE_VIEW", "USER_VIEW"}, nil},
		{"privileges the actor does not hold", national, []string{"ROLE_VIEW", "MEMBER_VIEW"}, repository.ErrPrivilegeNotHeld},
		{"unknown privilege", national, []string{"NOT_A_PRIVILEGE"}, repository.ErrPrivilegeNotFound},
		{"regional actor cannot add privileges", regional, []string{"ROLE_VIEW", "USER_VIEW", "SCHEME_VIEW"}, repository.ErrPrivilegeNotHeld},
		{"keeping existing privileges needs no national grant", regional, []string{"ROLE_VIEW"}, nil},
	} {
		if err := roles.ReplaceRolePrivileges(ctxAs, created.ID, tc.codes, tc.actor, "auditor"); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if codes, err := roles.RolePrivileges(ctx, created.ID); err != nil || !reflect.DeepEqual(codes, []string{"ROLE_VIEW"}) {
		t.Fatalf("privileges after changes: %v %v", codes, err)
	}
	var audited int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM access_audit_log WHERE table_name = 'role_privilege' AND subject_role_id = $1 AND actor = 'auditor'`, created.ID).Scan(&audited); err != nil || audited != 3 {
		t.Fatalf("audit rows = %d (%v), want 2 grants and 1 removal", audited, err)
	}
	if held, err := roles.HoldsNationally(ctx, national, "ROLE_CREATE"); err != nil || !held {
		t.Fatalf("national holder: %v %v", held, err)
	}
	if held, err := roles.HoldsNationally(ctx, regional, "ROLE_CREATE"); err != nil || held {
		t.Fatalf("regional holder: %v %v", held, err)
	}
	if _, err := roles.RolePrivileges(ctx, 0); !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("missing role: %v", err)
	}
}

// An inactive role grants nothing and can't be newly assigned, but its assignments are kept.
func TestRoleStatus(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL")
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
	var userID, clerkID int64
	var userUUID pgtype.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES('status-test','x','status-test@example.com','active','test') RETURNING id, uuid`).Scan(&userID, &userUUID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM role WHERE role_code = 'CLERK'`).Scan(&clerkID); err != nil {
		t.Fatal(err)
	}
	unit := `(SELECT id FROM organisation_unit_hierrachy WHERE parent_id IS NULL ORDER BY id LIMIT 1)`
	if _, err := tx.Exec(ctx, `INSERT INTO user_role(user_id,role_id,organisation_unit_id,effective_start_date,is_primary,assigned_by)
 SELECT $1, id, `+unit+`, CURRENT_TIMESTAMP - interval '1 day', role_code = 'CLERK', 'test' FROM role WHERE role_code IN ('CLERK', 'RECEPTIONIST')`, userID); err != nil {
		t.Fatal(err)
	}
	var unitID int64
	if err := tx.QueryRow(ctx, unit).Scan(&unitID); err != nil {
		t.Fatal(err)
	}
	auth := repository.NewAuthRepository(tx)
	roles := repository.NewRoleRepository(tx)
	privileges := func() map[string]bool {
		t.Helper()
		codes, err := auth.ListActivePrivilegeCodes(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		held := map[string]bool{}
		for _, code := range codes {
			held[code] = true
		}
		return held
	}
	var clerkOnly string
	if err := tx.QueryRow(ctx, `SELECT p.privilege_code FROM role_privilege g JOIN privilege p ON p.id = g.privilege_id JOIN role r ON r.id = g.role_id
 WHERE r.role_code = 'CLERK' AND g.effective_end_date IS NULL AND p.id NOT IN (SELECT g2.privilege_id FROM role_privilege g2 JOIN role r2 ON r2.id = g2.role_id
  WHERE r2.role_code = 'RECEPTIONIST' AND g2.effective_end_date IS NULL) ORDER BY 1 LIMIT 1`).Scan(&clerkOnly); err != nil {
		t.Fatalf("a privilege only Clerk grants: %v", err)
	}
	if !privileges()[clerkOnly] {
		t.Fatalf("clerk should grant %s", clerkOnly)
	}

	role, err := roles.SetRoleStatus(ctx, clerkID, "INACTIVE", "status-test-admin")
	if err != nil || role.Status != "INACTIVE" {
		t.Fatalf("deactivate: %+v %v", role, err)
	}
	if privileges()[clerkOnly] {
		t.Fatal("an inactive role must not grant privileges")
	}
	codes, err := auth.ListActiveRoleCodes(ctx, userID)
	if err != nil || len(codes) != 1 || codes[0] != "RECEPTIONIST" {
		t.Fatalf("active role codes = %v, %v", codes, err)
	}
	// It can't be given to anyone new, but resending the user's current assignments keeps it.
	if err := roles.AssignPrimary(ctx, userUUID, model.RoleAssignment{RoleName: "Clerk", OrganisationUnitID: &unitID}, "test"); !errors.Is(err, repository.ErrRoleInactive) {
		t.Fatalf("assign inactive role: %v", err)
	}
	keep := []model.RoleAssignment{{RoleName: "Receptionist", OrganisationUnitID: &unitID}, {RoleName: "Clerk", OrganisationUnitID: &unitID}}
	if err := roles.ReplaceActive(ctx, userUUID, keep[:1], "test"); err != nil {
		t.Fatalf("leave the inactive role out: %v", err)
	}
	var clerkHeld bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_role WHERE user_id = $1 AND role_id = $2 AND (effective_end_date IS NULL OR effective_end_date > CURRENT_TIMESTAMP))`, userID, clerkID).Scan(&clerkHeld); err != nil || !clerkHeld {
		t.Fatalf("the inactive role's assignment must be kept: %v %v", clerkHeld, err)
	}
	listed, err := roles.ListActiveByUser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{}
	for _, a := range listed[userID] {
		statuses[a.RoleName] = a.RoleStatus
	}
	if statuses["Clerk"] != "INACTIVE" || statuses["Receptionist"] != "ACTIVE" {
		t.Fatalf("listed statuses %v", statuses)
	}
	// Resending it with the others is accepted too (CURRENT_TIMESTAMP is fixed in this transaction, so check only the error).
	if err := roles.ReplaceActive(ctx, userUUID, keep, "test"); err != nil {
		t.Fatalf("resend assignments: %v", err)
	}

	// Activating it again restores what the assignment grants.
	if _, err := roles.SetRoleStatus(ctx, clerkID, "ACTIVE", "status-test-admin"); err != nil {
		t.Fatal(err)
	}
	if !privileges()[clerkOnly] {
		t.Fatal("reactivating the role must restore its privileges")
	}
	if _, err := roles.SetRoleStatus(ctx, clerkID, "PAUSED", "x"); !errors.Is(err, repository.ErrInvalidRoleStatus) {
		t.Fatalf("bad status: %v", err)
	}

	// The last administrators' role can't be switched off.
	if _, err := tx.Exec(ctx, `UPDATE "user" SET is_active = FALSE WHERE id IN (SELECT user_id FROM user_role JOIN role ON role.id = user_role.role_id
 WHERE role.role_code = 'SCHEME_ADMINISTRATOR') AND id <> $1`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_role(user_id,role_id,organisation_unit_id,effective_start_date,assigned_by)
 SELECT $1, id, `+unit+`, CURRENT_TIMESTAMP - interval '1 day', 'test' FROM role WHERE role_code = 'SCHEME_ADMINISTRATOR'`, userID); err != nil {
		t.Fatal(err)
	}
	var adminRole int64
	if err := tx.QueryRow(ctx, `SELECT id FROM role WHERE role_code = 'SCHEME_ADMINISTRATOR'`).Scan(&adminRole); err != nil {
		t.Fatal(err)
	}
	if _, err := roles.SetRoleStatus(ctx, adminRole, "INACTIVE", "x"); !errors.Is(err, repository.ErrLastAdministrator) {
		t.Fatalf("deactivating the last administrators' role: %v", err)
	}
}

// SCHEME_USER is active and covers day-to-day scheme work, without administration.
func TestSchemeUserRole(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL")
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
	var userID int64
	if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES('scheme-user-test','x','scheme-user-test@example.com','active','test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_role(user_id,role_id,organisation_unit_id,effective_start_date,is_primary,assigned_by)
 SELECT $1, id, (SELECT id FROM organisation_unit_hierrachy WHERE parent_id IS NULL ORDER BY id LIMIT 1), CURRENT_TIMESTAMP - interval '1 day', TRUE, 'test'
 FROM role WHERE role_code = 'SCHEME_USER' AND status = 'ACTIVE'`, userID); err != nil {
		t.Fatal(err)
	}
	codes, err := repository.NewAuthRepository(tx).ListActivePrivilegeCodes(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]bool{}
	for _, code := range codes {
		held[code] = true
	}
	for _, code := range []string{"MEMBER_CREATE", "POLICY_MEMBER_ADD", "GROUP_MEMBER_ADD", "CLAIM_CREATE", "CLAIM_SUBMIT", "ELIGIBILITY_CHECK"} {
		if !held[code] {
			t.Errorf("scheme user lacks %s (has %v)", code, codes)
		}
	}
	for _, code := range []string{"MEMBER_DEACTIVATE", "POLICY_MEMBER_REMOVE", "CLAIM_DELETE", "CLAIM_APPROVE", "PAYMENT_CREATE", "PREMIUM_WAIVE", "USER_VIEW", "ROLE_VIEW", "SCHEME_CREATE", "PRODUCT_CREATE", "REPORT_VIEW", "AUDIT_LOG_VIEW"} {
		if held[code] {
			t.Errorf("scheme user must not hold %s", code)
		}
	}
}
