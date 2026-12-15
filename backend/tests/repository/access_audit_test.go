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

// authenticatedContext returns a context carrying the auditor principal.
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

// Triggers live on the real tables, so fixtures go there in a rolled-back transaction.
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
	if err := tx.QueryRow(ctx, `SELECT (SELECT id FROM role WHERE role_code='SCHEME_ADMINISTRATOR'), (SELECT id FROM role WHERE role_code='SCHEME_USER')`).Scan(&firstRole, &secondRole); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES('audit-subject','x','audit-subject@example.com','active','test') RETURNING id, uuid`).Scan(&userID, &userUUID); err != nil {
		t.Fatal(err)
	}
	// Written without an application actor: the row's assigned_by is recorded.
	if _, err := tx.Exec(ctx, `INSERT INTO user_role(user_id,role_id,effective_start_date,is_primary,assigned_by) VALUES($1,$2,CURRENT_TIMESTAMP - interval '1 day',TRUE,'seed')`, userID, firstRole); err != nil {
		t.Fatal(err)
	}
	var actor string
	var actorID *int64
	if err := tx.QueryRow(ctx, `SELECT actor, actor_user_id FROM access_audit_log WHERE table_name='user_role' AND operation='INSERT' AND subject_user_id=$1`, userID).Scan(&actor, &actorID); err != nil {
		t.Fatal(err)
	}
	if actor != "seed" || actorID != nil {
		t.Fatalf("seed insert actor = %q %v, want assigned_by", actor, actorID)
	}
	// With neither an actor nor a name on the row, the database login is recorded.
	if _, err := tx.Exec(ctx, `UPDATE user_role SET assigned_by = '' WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT actor FROM access_audit_log WHERE table_name='user_role' AND operation='UPDATE' AND subject_user_id=$1`, userID).Scan(&actor); err != nil || !strings.HasPrefix(actor, "db:") {
		t.Fatalf("unnamed update actor = %q (%v), want the database login", actor, err)
	}

	// An API role change records the user, the ended assignment and the new one.
	if err := repository.NewRoleRepository(tx).AssignPrimary(authenticatedContext(t), userUUID, "Scheme User", "auditor"); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, `SELECT operation, actor, actor_user_id, before->>'effective_end_date' IS NULL, after->>'effective_end_date' IS NULL, COALESCE(after->>'role_id','')
		FROM access_audit_log WHERE table_name='user_role' AND subject_user_id=$1 AND actor='auditor' ORDER BY operation DESC`, userID)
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
		(SELECT count(*) FROM access_audit_log WHERE table_name='role_privilege' AND subject_role_id=$3 AND subject_user_id IS NULL
			AND after->>'created_by'='test')`,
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

// Data changes are audited under their record's unit and listed through the viewer's scope.
func TestDataChangesAreAuditedAndScoped(t *testing.T) {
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
	// The package's scheme unit is the facility; another facility and the national unit host viewers.
	var policyID, facility, otherFacility, national int64
	if err := tx.QueryRow(ctx, `SELECT policy.id, scheme.organisation_unit_id FROM policy JOIN scheme ON scheme.id = policy.scheme_id
 WHERE scheme.organisation_unit_id IS NOT NULL ORDER BY policy.id LIMIT 1`).Scan(&policyID, &facility); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM organisation_unit_hierrachy WHERE hierarchy_level = 6 AND id <> $1 ORDER BY id LIMIT 1`, facility).Scan(&otherFacility); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM organisation_unit_hierrachy WHERE parent_id IS NULL ORDER BY id LIMIT 1`).Scan(&national); err != nil {
		t.Fatal(err)
	}
	var memberID, enrolmentID, invoiceID int64
	if err := tx.QueryRow(ctx, `INSERT INTO member(number,first_name,last_name,date_of_birth,status,created_by)
 VALUES('AUDIT-T-1','Audit','Member','1990-01-01','active','audit-creator') RETURNING id`).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO policy_member(member_id,effective_date,status,policy_id,created_by,is_principal)
 VALUES($1,CURRENT_DATE,'active',$2,'audit-creator',TRUE) RETURNING id`, memberID, policyID).Scan(&enrolmentID); err != nil {
		t.Fatal(err)
	}
	// Once enrolled, the member's changes are filed under the scheme's unit.
	if _, err := tx.Exec(ctx, `UPDATE member SET first_name = 'Audited', updated_by = 'audit-editor' WHERE id = $1`, memberID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `WITH premium AS (INSERT INTO policy_premium(policy_id,premium_amount,payment_frequency,effective_date,created_by)
 VALUES($1,1000,'ANNUALLY',CURRENT_DATE,'audit-creator') RETURNING id)
 INSERT INTO premium_invoice(invoice_number,policy_id,principal_policy_member_id,policy_premium_id,billing_period_start,billing_period_end,invoice_date,due_date,status,created_by)
 SELECT 'INV-AUDIT-T-1',$1,$2,id,CURRENT_DATE,CURRENT_DATE+364,CURRENT_DATE,CURRENT_DATE,'PARTIALLY_PAID','audit-creator' FROM premium RETURNING id`, policyID, enrolmentID).Scan(&invoiceID); err != nil {
		t.Fatal(err)
	}
	var userID int64
	if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES('audit-subject-2','secret-hash','audit-subject-2@example.com','active','audit-creator') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	check := func(table string, record int64, operation, actor string, unit *int64) {
		t.Helper()
		var gotActor string
		var gotUnit *int64
		var after string
		if err := tx.QueryRow(ctx, `SELECT actor, organisation_unit_id, COALESCE(after::text, '') FROM access_audit_log
 WHERE table_name = $1 AND record_id = $2 AND operation = $3 ORDER BY id DESC LIMIT 1`, table, record, operation).Scan(&gotActor, &gotUnit, &after); err != nil {
			t.Fatalf("%s %s %d: %v", operation, table, record, err)
		}
		if gotActor != actor || (unit == nil) != (gotUnit == nil) || (unit != nil && *gotUnit != *unit) {
			t.Fatalf("%s %s: actor %q unit %v, want %q %v", operation, table, gotActor, gotUnit, actor, unit)
		}
		if strings.Contains(after, "secret-hash") || strings.Contains(after, "password_hash") {
			t.Fatalf("%s %s stored a password hash: %s", operation, table, after)
		}
	}
	check("member", memberID, "INSERT", "audit-creator", nil)
	check("member", memberID, "UPDATE", "audit-editor", &facility)
	check("policy_member", enrolmentID, "INSERT", "audit-creator", &facility)
	check("premium_invoice", invoiceID, "INSERT", "audit-creator", &facility)
	check("user", userID, "INSERT", "audit-creator", nil)

	// Viewers belong to: the national unit, the facility, and another facility.
	viewer := func(name string, unit int64) int64 {
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES($1::text,'x',$1::text||'@example.com','active','test') RETURNING id`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_organization(user_id,organisation_unit_id,created_by) VALUES($1,$2,'test')`, id, unit); err != nil {
			t.Fatal(err)
		}
		return id
	}
	scoped := ctx
	audit := repository.NewAuditLogRepository(tx)
	sees := func(user int64, table string, record int64) bool {
		t.Helper()
		entries, _, err := audit.List(scoped, user, model.AuditFilter{TableName: table, RecordID: record, Page: 1, PageSize: 50})
		if err != nil {
			t.Fatal(err)
		}
		return len(entries) > 0
	}
	for _, tc := range []struct {
		name               string
		unit               int64
		member, newUserRow bool
	}{
		{"national viewer", national, true, true},
		{"viewer at the facility", facility, true, false},
		{"viewer at another facility", otherFacility, false, false},
	} {
		id := viewer("audit-viewer-"+strconv.FormatInt(tc.unit, 10), tc.unit)
		if got := sees(id, "member", memberID); got != tc.member {
			t.Errorf("%s sees the member's changes: %v, want %v", tc.name, got, tc.member)
		}
		if got := sees(id, "user", userID); got != tc.newUserRow {
			t.Errorf("%s sees the user change: %v, want %v", tc.name, got, tc.newUserRow)
		}
	}
	// Actor and table filters.
	national2 := viewer("audit-viewer-national-2", national)
	entries, total, err := audit.List(scoped, national2, model.AuditFilter{Actor: "audit-edit", TableName: "member", Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(entries) != 1 || entries[0].Operation != "UPDATE" || entries[0].RecordID == nil || *entries[0].RecordID != memberID {
		t.Fatalf("actor filter: total %d entries %+v err %v", total, entries, err)
	}
}

// A user's privileges come only from roles the app assigns, held now, through grants in effect now.
func TestUserPrivilegesComeFromCurrentRolesAndGrants(t *testing.T) {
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
	var userID, schemeUser int64
	if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES('privilege-subject','x','privilege-subject@example.com','active','test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM role WHERE role_code = 'SCHEME_USER'`).Scan(&schemeUser); err != nil {
		t.Fatal(err)
	}
	// Scheme User grants exactly: MEMBER_VIEW now, CLAIM_VIEW ended, GROUP_VIEW not yet started.
	if _, err := tx.Exec(ctx, `DELETE FROM role_privilege WHERE role_id = $1`, schemeUser); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO role_privilege(role_id, privilege_id, effective_start_date, effective_end_date, created_by)
 SELECT $1, id, CASE privilege_code WHEN 'GROUP_VIEW' THEN CURRENT_TIMESTAMP + interval '1 day' ELSE CURRENT_TIMESTAMP - interval '2 days' END,
  CASE privilege_code WHEN 'CLAIM_VIEW' THEN CURRENT_TIMESTAMP - interval '1 day' END, 'test'
 FROM privilege WHERE privilege_code IN ('MEMBER_VIEW', 'CLAIM_VIEW', 'GROUP_VIEW')`, schemeUser); err != nil {
		t.Fatal(err)
	}
	// Held now: Scheme User and a pre-#82 role the app hides. Ended: Scheme Administrator.
	if _, err := tx.Exec(ctx, `INSERT INTO user_role(user_id, role_id, effective_start_date, effective_end_date, is_primary, assigned_by)
 SELECT $1, id, CURRENT_TIMESTAMP - interval '1 day', CASE role_code WHEN 'SCHEME_ADMINISTRATOR' THEN CURRENT_TIMESTAMP - interval '1 hour' END, role_code = 'SCHEME_USER', 'test'
 FROM role WHERE role_code IN ('SCHEME_USER', 'CLERK', 'SCHEME_ADMINISTRATOR')`, userID); err != nil {
		t.Fatal(err)
	}
	codes, err := repository.NewAuthRepository(tx).ListActivePrivilegeCodes(ctx, userID)
	if err != nil || strings.Join(codes, ",") != "MEMBER_VIEW" {
		t.Fatalf("privileges = %v (%v), want only MEMBER_VIEW", codes, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE privilege SET status = 'INACTIVE' WHERE privilege_code = 'MEMBER_VIEW'`); err != nil {
		t.Fatal(err)
	}
	if codes, err := repository.NewAuthRepository(tx).ListActivePrivilegeCodes(ctx, userID); err != nil || len(codes) != 0 {
		t.Fatalf("an inactive privilege must not count: %v %v", codes, err)
	}
}
