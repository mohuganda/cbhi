package repository_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type auditorToken struct{}

func (auditorToken) Verify(string) (model.Principal, error) {
	return model.Principal{UserID: 7777, Username: "auditor"}, nil
}

// authenticatedContext returns a context carrying the auditor principal, as
// the API's middleware would set it.
func authenticatedContext(t *testing.T) context.Context {
	t.Helper()
	var ctx context.Context
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(auditorToken{})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { ctx = r.Context() })).ServeHTTP(httptest.NewRecorder(), r)
	if ctx == nil {
		t.Fatal("authentication failed")
	}
	return ctx
}

// Opt-in PostgreSQL test against the migrated schema. The audit triggers live
// on the real tables, so fixtures are written there inside a transaction that
// is rolled back.
func TestAccessChangesAreAudited(t *testing.T) {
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

	var firstRole, secondRole, userID int64
	var userUUID pgtype.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO role(role_code,role_name,created_by) VALUES('AUDIT_TEST_A','Audit Test A','test') RETURNING id`).Scan(&firstRole); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO role(role_code,role_name,created_by) VALUES('AUDIT_TEST_B','Audit Test B','test') RETURNING id`).Scan(&secondRole); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES('audit-subject','x','audit-subject@example.com','active','test') RETURNING id, uuid`).Scan(&userID, &userUUID); err != nil {
		t.Fatal(err)
	}
	// Written without an application actor: the database login is recorded.
	if _, err := tx.Exec(ctx, `INSERT INTO user_role(user_id,role_id,effective_start_date,is_primary,assigned_by) VALUES($1,$2,CURRENT_TIMESTAMP - interval '1 day',TRUE,'seed')`, userID, firstRole); err != nil {
		t.Fatal(err)
	}
	var actor string
	var actorID *int64
	if err := tx.QueryRow(ctx, `SELECT actor, actor_user_id FROM access_audit_log WHERE table_name='user_role' AND operation='INSERT' AND subject_user_id=$1`, userID).Scan(&actor, &actorID); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(actor, "db:") || actorID != nil {
		t.Fatalf("seed insert actor = %q %v, want the database login", actor, actorID)
	}

	// A role change through the API records the authenticated user, with the
	// ended assignment's before/after and the new assignment.
	if err := repository.NewRoleRepository(tx).ReplaceActive(authenticatedContext(t), userUUID, []string{"Audit Test B"}, "auditor"); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, `SELECT operation, actor, actor_user_id, before->>'effective_end_date' IS NULL, after->>'effective_end_date' IS NULL, COALESCE(after->>'role_id','')
		FROM access_audit_log WHERE table_name='user_role' AND subject_user_id=$1 AND actor='auditor' ORDER BY id`, userID)
	if err != nil {
		t.Fatal(err)
	}
	type entry struct {
		operation, actor, role string
		actorID                int64
		openBefore, openAfter  bool
	}
	var entries []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.operation, &e.actor, &e.actorID, &e.openBefore, &e.openAfter, &e.role); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	rows.Close()
	if len(entries) != 2 || entries[0].operation != "UPDATE" || !entries[0].openBefore || entries[0].openAfter ||
		entries[1].operation != "INSERT" || entries[1].role != strconv.FormatInt(secondRole, 10) || entries[0].actorID != 7777 || entries[1].actorID != 7777 {
		t.Fatalf("role change entries = %+v", entries)
	}

	// Unit assignments and role privileges are audited too.
	var unitID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM organisation_unit_hierrachy ORDER BY id LIMIT 1`).Scan(&unitID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_organization(user_id,organisation_unit_id,created_by) VALUES($1,$2,'test')`, userID, unitID); err != nil {
		t.Fatal(err)
	}
	var privilegeID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM privilege ORDER BY id LIMIT 1`).Scan(&privilegeID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO role_privilege(privilege_id,role_id,effective_start_date,created_by) VALUES($1,$2,CURRENT_TIMESTAMP,'test')`, privilegeID, secondRole); err != nil {
		t.Fatal(err)
	}
	var unitEntries, privilegeEntries int
	if err := tx.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM access_audit_log WHERE table_name='user_organization' AND subject_user_id=$1 AND after->>'organisation_unit_id'=($2::bigint)::text),
		(SELECT count(*) FROM access_audit_log WHERE table_name='role_privilege' AND subject_role_id=$3 AND subject_user_id IS NULL)`,
		userID, unitID, secondRole).Scan(&unitEntries, &privilegeEntries); err != nil {
		t.Fatal(err)
	}
	if unitEntries != 1 || privilegeEntries != 1 {
		t.Fatalf("unit entries %d, privilege entries %d; want 1 each", unitEntries, privilegeEntries)
	}

	// An update that changes nothing is not recorded.
	var before, after int
	_ = tx.QueryRow(ctx, `SELECT count(*) FROM access_audit_log`).Scan(&before)
	if _, err := tx.Exec(ctx, `UPDATE user_organization SET status=status WHERE user_id=$1`, userID); err != nil {
		t.Fatal(err)
	}
	_ = tx.QueryRow(ctx, `SELECT count(*) FROM access_audit_log`).Scan(&after)
	if after != before {
		t.Fatalf("a no-op update added %d audit rows", after-before)
	}

	// The log cannot be edited or deleted.
	for _, statement := range []string{`UPDATE access_audit_log SET actor='someone else'`, `DELETE FROM access_audit_log`} {
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sp.Exec(ctx, statement); err == nil {
			t.Fatalf("%s succeeded on the append-only log", statement)
		}
		_ = sp.Rollback(ctx)
	}
}
