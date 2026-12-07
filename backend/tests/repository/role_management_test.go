package repository_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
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
