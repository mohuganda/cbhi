package repository_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test: all fixtures are temporary and rolled back.
func TestLastAdministratorCannotBeRemoved(t *testing.T) {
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
	// Users 1, 2 Scheme Administrators; 3 the only IMIS Administrator; 4 a clerk; 5 inactive.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE "user"(LIKE public."user" INCLUDING ALL);
 CREATE TEMP TABLE role(LIKE public.role INCLUDING ALL);
 CREATE TEMP TABLE user_role(LIKE public.user_role INCLUDING ALL);
 INSERT INTO role(id,role_code,role_name,created_by) OVERRIDING SYSTEM VALUE VALUES
  (1,'SCHEME_ADMINISTRATOR','Scheme Administrator','test'),(2,'IMIS_ADMINISTRATOR','IMIS Administrator','test'),(3,'CLERK','Clerk','test');
 INSERT INTO "user"(id,uuid,username,password_hash,email,status,is_active,created_by) OVERRIDING SYSTEM VALUE VALUES
  (1,'00000000-0000-0000-0000-000000000001','a','x','a@example.com','active',TRUE,'test'),
  (2,'00000000-0000-0000-0000-000000000002','b','x','b@example.com','active',TRUE,'test'),
  (3,'00000000-0000-0000-0000-000000000003','c','x','c@example.com','active',TRUE,'test'),
  (4,'00000000-0000-0000-0000-000000000004','d','x','d@example.com','active',TRUE,'test'),
  (5,'00000000-0000-0000-0000-000000000005','e','x','e@example.com','inactive',FALSE,'test');
 INSERT INTO user_role(user_id,role_id,organisation_unit_id,effective_start_date,is_primary,assigned_by) VALUES
  (1,1,1,CURRENT_TIMESTAMP - interval '1 day',TRUE,'test'),(2,1,1,CURRENT_TIMESTAMP - interval '1 day',TRUE,'test'),
  (3,2,1,CURRENT_TIMESTAMP - interval '1 day',TRUE,'test'),(4,3,1,CURRENT_TIMESTAMP - interval '1 day',TRUE,'test'),
  (5,1,1,CURRENT_TIMESTAMP - interval '1 day',TRUE,'test');`); err != nil {
		t.Fatal(err)
	}
	uuid := func(id int) pgtype.UUID {
		var value pgtype.UUID
		_ = value.Scan("00000000-0000-0000-0000-00000000000" + string(rune('0'+id)))
		return value
	}
	roles := repository.NewRoleRepository(tx)
	unit := int64(1)
	users := repository.NewUserRepository(tx)
	isAdmin := func(id int, code string) bool {
		var held bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_role JOIN role ON role.id=user_role.role_id
			WHERE user_role.user_id=$1 AND role.role_code=$2 AND (user_role.effective_end_date IS NULL OR user_role.effective_end_date > CURRENT_TIMESTAMP))`, id, code).Scan(&held); err != nil {
			t.Fatal(err)
		}
		return held
	}

	// With two Scheme Administrators, one can lose the role.
	if err := roles.ReplaceActive(ctx, uuid(1), []model.RoleAssignment{{RoleName: "Clerk"}}, "test"); err != nil {
		t.Fatalf("removing one of two administrators: %v", err)
	}
	// User 2 is now the last active one: every removal is refused.
	if err := roles.ReplaceActive(ctx, uuid(2), []model.RoleAssignment{{RoleName: "Clerk"}}, "test"); !errors.Is(err, repository.ErrLastAdministrator) {
		t.Fatalf("replace roles of the last administrator: %v", err)
	}
	if err := roles.AssignPrimary(ctx, uuid(2), model.RoleAssignment{RoleName: "Clerk", OrganisationUnitID: &unit}, "test"); !errors.Is(err, repository.ErrLastAdministrator) {
		t.Fatalf("assign another primary role to the last administrator: %v", err)
	}
	if _, err := users.Update(ctx, &model.User{UUID: uuid(2), Username: "b", Email: "b@example.com", Status: "inactive", IsActive: false, UpdatedBy: ptr("test")}); !errors.Is(err, repository.ErrLastAdministrator) {
		t.Fatalf("deactivate the last administrator: %v", err)
	}
	if err := users.Delete(ctx, uuid(2)); !errors.Is(err, repository.ErrLastAdministrator) {
		t.Fatalf("delete the last administrator: %v", err)
	}
	if !isAdmin(2, "SCHEME_ADMINISTRATOR") {
		t.Fatal("refused changes must leave the administrator in place")
	}
	var active, current bool
	if err := tx.QueryRow(ctx, `SELECT is_active, is_current FROM "user" WHERE id=2`).Scan(&active, &current); err != nil || !active || !current {
		t.Fatalf("refused changes must leave the account active: active=%v current=%v %v", active, current, err)
	}
	// The same applies to the only IMIS Administrator.
	if err := roles.ReplaceActive(ctx, uuid(3), []model.RoleAssignment{{RoleName: "Clerk"}}, "test"); !errors.Is(err, repository.ErrLastAdministrator) {
		t.Fatalf("replace roles of the only IMIS administrator: %v", err)
	}
	// Changes that don't affect administrators are unaffected.
	if err := roles.ReplaceActive(ctx, uuid(4), []model.RoleAssignment{{RoleName: "Clerk"}, {RoleName: "Scheme Administrator"}}, "test"); err != nil {
		t.Fatalf("granting a role: %v", err)
	}
	// Now there are two Scheme Administrators again, so user 2 can step down.
	if err := roles.AssignPrimary(ctx, uuid(2), model.RoleAssignment{RoleName: "Clerk", OrganisationUnitID: &unit}, "test"); err != nil {
		t.Fatalf("removing one of two administrators: %v", err)
	}
	if _, err := users.Update(ctx, &model.User{UUID: uuid(1), Username: "a", Email: "a@example.com", Status: "inactive", IsActive: false, UpdatedBy: ptr("test")}); err != nil {
		t.Fatalf("deactivating a non-administrator: %v", err)
	}
}

func ptr(value string) *string { return &value }
