package repository_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test on the real tables, rolled back: editing roles and the privileges they grant.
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

	// An administrator, a scheme user, and a former administrator whose role assignment has ended.
	var admin, user, former, schemeUserRole, retiredRole int64
	if err := tx.QueryRow(ctx, `SELECT (SELECT id FROM role WHERE role_code = 'SCHEME_USER'), (SELECT id FROM role WHERE role_code = 'IMIS_ADMINISTRATOR')`).Scan(&schemeUserRole, &retiredRole); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, role, ends string
		id               *int64
	}{
		{"role-test-admin", "SCHEME_ADMINISTRATOR", "NULL", &admin},
		{"role-test-user", "SCHEME_USER", "NULL", &user},
		{"role-test-former", "SCHEME_ADMINISTRATOR", "CURRENT_TIMESTAMP - interval '1 hour'", &former},
	} {
		if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES($1::text,'x',$1::text||'@example.com','active','test') RETURNING id`, row.name).Scan(row.id); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_role(user_id,role_id,effective_start_date,effective_end_date,is_primary,assigned_by)
 SELECT $1, id, CURRENT_TIMESTAMP - interval '1 day', `+row.ends+`, TRUE, 'test' FROM role WHERE role_code = $2`, *row.id, row.role); err != nil {
			t.Fatal(err)
		}
	}
	// Start Scheme User from no privileges so the counts below are exact.
	if _, err := tx.Exec(ctx, `DELETE FROM role_privilege WHERE role_id = $1`, schemeUserRole); err != nil {
		t.Fatal(err)
	}
	// The audit log is append-only, so count only the entries this test adds.
	const auditedQuery = `SELECT COUNT(*) FROM access_audit_log WHERE table_name = 'role_privilege' AND subject_role_id = $1 AND actor = 'auditor'`
	var auditedBefore int
	if err := tx.QueryRow(ctx, auditedQuery, schemeUserRole).Scan(&auditedBefore); err != nil {
		t.Fatal(err)
	}

	roles := repository.NewRoleRepository(tx)
	// Since #82 folded IMIS Administrators into it, Scheme Administrator also grants their privileges.
	var adminRole int64
	if err := tx.QueryRow(ctx, `SELECT id FROM role WHERE role_code = 'SCHEME_ADMINISTRATOR'`).Scan(&adminRole); err != nil {
		t.Fatal(err)
	}
	adminCodes, err := roles.RolePrivileges(ctx, adminRole)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"USER_VIEW", "USER_ROLE_ASSIGN", "ROLE_UPDATE", "PRIVILEGE_ASSIGN", "AUDIT_LOG_VIEW", "MEMBER_VIEW"} {
		if !slices.Contains(adminCodes, code) {
			t.Fatalf("Scheme Administrator should grant %s: %v", code, adminCodes)
		}
	}
	ctxAs := authenticatedContext(t)
	for _, tc := range []struct {
		name  string
		actor int64
		codes []string
		want  error
	}{
		{"an administrator grants privileges their role grants", admin, []string{"MEMBER_VIEW", "POLICY_VIEW"}, nil},
		{"but not ones no role of theirs grants", admin, []string{"MEMBER_VIEW", "POLICY_VIEW", "CLAIM_APPROVE"}, repository.ErrPrivilegeNotHeld},
		{"an ended assignment grants nothing", former, []string{"MEMBER_VIEW", "POLICY_VIEW", "PRODUCT_VIEW"}, repository.ErrPrivilegeNotHeld},
		{"unknown privilege", admin, []string{"NOT_A_PRIVILEGE"}, repository.ErrPrivilegeNotFound},
		{"a scheme user cannot add what they lack", user, []string{"MEMBER_VIEW", "POLICY_VIEW", "PRODUCT_VIEW"}, repository.ErrPrivilegeNotHeld},
		{"keeping or removing privileges is always allowed", user, []string{"MEMBER_VIEW"}, nil},
	} {
		if err := roles.ReplaceRolePrivileges(ctxAs, schemeUserRole, tc.codes, tc.actor, "auditor"); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if codes, err := roles.RolePrivileges(ctx, schemeUserRole); err != nil || !reflect.DeepEqual(codes, []string{"MEMBER_VIEW"}) {
		t.Fatalf("privileges after changes: %v %v", codes, err)
	}
	var audited int
	if err := tx.QueryRow(ctx, auditedQuery, schemeUserRole).Scan(&audited); err != nil || audited-auditedBefore != 3 {
		t.Fatalf("new audit rows = %d (%v), want 2 grants and 1 removal", audited-auditedBefore, err)
	}

	description := "  Day-to-day scheme work  "
	updated, err := roles.UpdateRole(ctxAs, model.Role{ID: schemeUserRole, RoleName: " Scheme Operator ", Description: &description}, "auditor")
	if err != nil || updated.RoleCode != "SCHEME_USER" || updated.RoleName != "Scheme Operator" || *updated.Description != "Day-to-day scheme work" {
		t.Fatalf("update: %+v %v", updated, err)
	}
	listed, err := roles.List(ctx)
	if err != nil || !reflect.DeepEqual(listed[1], model.Role{ID: schemeUserRole, RoleCode: "SCHEME_USER", RoleName: "Scheme Operator", Description: updated.Description, IsSystem: true}) {
		t.Fatalf("list after rename: %+v %v", listed, err)
	}
	for _, tc := range []struct {
		name string
		role model.Role
		want error
	}{
		{"duplicate name, any case", model.Role{ID: schemeUserRole, RoleName: "scheme administrator"}, repository.ErrDuplicateRole},
		{"blank name", model.Role{ID: schemeUserRole, RoleName: "  "}, repository.ErrInvalidRoleName},
		{"switched-off role", model.Role{ID: retiredRole, RoleName: "IMIS"}, repository.ErrRoleNotFound},
		{"missing role", model.Role{ID: 0, RoleName: "Nobody"}, repository.ErrRoleNotFound},
	} {
		if _, err := roles.UpdateRole(ctxAs, tc.role, "auditor"); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, err := roles.RolePrivileges(ctx, retiredRole); !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("switched-off role privileges: %v", err)
	}
	if err := roles.ReplaceRolePrivileges(ctxAs, retiredRole, []string{}, admin, "auditor"); !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("switched-off role replace: %v", err)
	}

	// Creating roles: the code comes from the name and skips codes any role, listed or not, already uses.
	clerk, err := roles.CreateRole(ctxAs, model.Role{RoleName: " Data  Clerk! "}, []string{"MEMBER_VIEW"}, admin, "auditor")
	if err != nil || clerk.RoleCode != "DATA_CLERK" || clerk.RoleName != "Data  Clerk!" || clerk.IsSystem {
		t.Fatalf("create: %+v %v", clerk, err)
	}
	if codes, err := roles.RolePrivileges(ctx, clerk.ID); err != nil || !reflect.DeepEqual(codes, []string{"MEMBER_VIEW"}) {
		t.Fatalf("new role privileges: %v %v", codes, err)
	}
	manager, err := roles.CreateRole(ctxAs, model.Role{RoleName: "Manager"}, []string{}, admin, "auditor")
	if err != nil || manager.RoleCode != "MANAGER_2" {
		t.Fatalf("a hidden role's code is taken, so the new one is numbered: %+v %v", manager, err)
	}
	for _, tc := range []struct {
		name  string
		role  string
		codes []string
		want  error
	}{
		{"name taken by a listed role, any case", "data  clerk!", nil, repository.ErrDuplicateRole},
		{"blank name", " ", nil, repository.ErrInvalidRoleName},
		{"privileges the creator lacks", "Claims", []string{"CLAIM_APPROVE"}, repository.ErrPrivilegeNotHeld},
	} {
		if _, err := roles.CreateRole(ctxAs, model.Role{RoleName: tc.role}, tc.codes, admin, "auditor"); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	var claims int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM role WHERE role_name = 'Claims'`).Scan(&claims); err != nil || claims != 0 {
		t.Fatalf("a refused create must not leave a role behind: %d %v", claims, err)
	}
	listed, err = roles.List(ctx)
	if err != nil || len(listed) != 4 {
		t.Fatalf("the new roles are listed and old ones stay hidden: %+v %v", listed, err)
	}

	// The new role can be assigned, and then cannot be deleted until nobody holds it.
	var userUUID pgtype.UUID
	if err := tx.QueryRow(ctx, `SELECT uuid FROM "user" WHERE id = $1`, user).Scan(&userUUID); err != nil {
		t.Fatal(err)
	}
	if err := roles.AssignPrimary(ctxAs, userUUID, "Data  Clerk!", "auditor"); err != nil {
		t.Fatalf("assign the new role: %v", err)
	}
	var inUse repository.RoleInUseError
	if err := roles.DeleteRole(ctxAs, clerk.ID, "auditor"); !errors.As(err, &inUse) || inUse.Users != 1 {
		t.Fatalf("delete a held role: %v", err)
	}
	if err := roles.AssignPrimary(ctxAs, userUUID, "Scheme Operator", "auditor"); err != nil {
		t.Fatal(err)
	}
	if err := roles.DeleteRole(ctxAs, clerk.ID, "auditor"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	for _, tc := range []struct {
		name string
		id   int64
		want error
	}{
		{"already deleted", clerk.ID, repository.ErrRoleNotFound},
		{"system role", schemeUserRole, repository.ErrSystemRole},
		{"hidden role", retiredRole, repository.ErrRoleNotFound},
	} {
		if err := roles.DeleteRole(ctxAs, tc.id, "auditor"); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if err := roles.AssignPrimary(ctxAs, userUUID, "Data  Clerk!", "auditor"); !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("a deleted role cannot be assigned: %v", err)
	}
	// A deleted role's name is free again, and its code is not reused.
	again, err := roles.CreateRole(ctxAs, model.Role{RoleName: "Data  Clerk!"}, nil, admin, "auditor")
	if err != nil || again.RoleCode != "DATA_CLERK_2" {
		t.Fatalf("recreate: %+v %v", again, err)
	}

	privileges, err := roles.ListPrivileges(ctx)
	if err != nil || len(privileges) == 0 || privileges[0].Code == "" || privileges[0].Name == "" {
		t.Fatalf("privilege catalogue: %d %v", len(privileges), err)
	}
}
