package repository_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// This test is self-contained: it uses only temporary tables and rolls back all
// fixtures. It can run against an empty, isolated PostgreSQL database.
func TestSoftDeletePostgres(t *testing.T) {
	url := os.Getenv("CBHI_SOFT_DELETE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set CBHI_SOFT_DELETE_TEST_DATABASE_URL for isolated PostgreSQL tests")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	targets := map[string]string{
		"users": "user", "members": "member", "groups": "group", "group-types": "group_type", "group-members": "group_member",
		"organisations": "organization", "organisation-types": "organisation_type", "organisation-units": "organisation_unit_hierrachy",
		"locations": "location", "schemes": "scheme", "policies": "policy", "policy-members": "policy_member", "policy-services": "policy_service",
		"policy-premiums": "policy_premium", "providers": "provider", "provider-services": "provider_service", "services": "service",
		"encounters": "service_encounter", "service-utilizations": "service_utilization", "roles": "role", "relationship-types": "relationship_type",
	}
	for _, table := range targets {
		_, err = tx.Exec(ctx, `CREATE TEMP TABLE `+pgx.Identifier{table}.Sanitize()+`(
   id bigint PRIMARY KEY, uuid uuid DEFAULT gen_random_uuid(), status text DEFAULT 'ACTIVE', note text DEFAULT 'retain',
   organisation_unit_id bigint, scheme_id bigint, policy_id bigint, member_id bigint, policy_member_id bigint, provider_id bigint, encounter_id bigint,
   parent_id bigint, hierarchy_level int DEFAULT 6, is_current boolean NOT NULL DEFAULT TRUE,
   org_unit_name text DEFAULT 'Unit', role_name text DEFAULT 'Role', group_number text, group_name text, group_type_id bigint,
   total_members bigint, male_members bigint, female_members bigint, facility_group_sequence bigint,
   registration_date date, registration_number text, phone_number text, email text, created_at timestamp DEFAULT CURRENT_TIMESTAMP,
   created_by text DEFAULT 'tester', updated_at timestamp DEFAULT CURRENT_TIMESTAMP, updated_by text,
   code text DEFAULT 'MATCH', country text DEFAULT 'Uganda', sub_region text, district text, county text, subcounty text,
   division text, parish text, village text, scheme_code text, name text, scheme_type text, description text,
   start_date date, end_date date, is_active boolean DEFAULT TRUE, policy_code text, effective_date date, expiry_date date,
   premium_amount numeric, payment_frequency text, max_dependants integer
  )`)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO `+pgx.Identifier{table}.Sanitize()+`(id,organisation_unit_id,scheme_id,policy_id,member_id,policy_member_id,provider_id,encounter_id) VALUES(1,1,1,1,1,1,1,1),(2,2,2,2,2,2,2,2)`)
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE group_address(id bigint, group_id bigint, country text, sub_region text, district text, county text, subcounty text, parish text, village text, is_primary boolean, effective_start_date timestamp);
 CREATE TEMP TABLE group_enrollment (id bigint, group_id bigint, policy_id bigint, start_date date, end_date date);
 CREATE TEMP TABLE group_enrollment_copayment (group_enrollment_id bigint, service_type text, copayment_amount numeric);
 CREATE TEMP TABLE group_premium_invoice (id bigint, group_enrollment_id bigint, total_premium_amount numeric);
 CREATE TEMP TABLE group_premium_payment (id bigint, group_premium_invoice_id bigint, payment_date date);
 CREATE TEMP TABLE group_premium_payment_allocation (group_premium_payment_id bigint, amount_applied numeric)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE user_organization(user_id bigint,organisation_unit_id bigint,status text,effective_from date,effective_to date);
 INSERT INTO user_organization VALUES(7,1,'ACTIVE',CURRENT_DATE,NULL),(1,1,'ACTIVE',CURRENT_DATE,NULL),(2,2,'ACTIVE',CURRENT_DATE,NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	global := map[string]bool{"group-types": true, "organisations": true, "organisation-types": true, "locations": true, "services": true, "roles": true, "relationship-types": true}
	for resource, table := range targets {
		t.Run(resource, func(t *testing.T) {
			sub, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer sub.Rollback(ctx)
			repo := repository.NewSoftDeleteRepository(sub)
			quoted := pgx.Identifier{table}.Sanitize()
			var before, after string
			if err = sub.QueryRow(ctx, `SELECT (to_jsonb(t)-'is_current')::text FROM `+quoted+` t WHERE id=1`).Scan(&before); err != nil {
				t.Fatal(err)
			}
			var key any = int64(1)
			if resource == "users" {
				var uuid string
				if err = sub.QueryRow(ctx, `SELECT uuid::text FROM "user" WHERE id=1`).Scan(&uuid); err != nil {
					t.Fatal(err)
				}
				key = uuid
			}
			if err = repo.Delete(ctx, resource, key, 7); err != nil {
				t.Fatal(err)
			}
			var current bool
			if err = sub.QueryRow(ctx, `SELECT is_current,(to_jsonb(t)-'is_current')::text FROM `+quoted+` t WHERE id=1`).Scan(&current, &after); err != nil {
				t.Fatal(err)
			}
			if current || before != after {
				t.Fatalf("delete modified something besides is_current: before=%s after=%s current=%v", before, after, current)
			}
			if err = repo.Delete(ctx, resource, key, 7); !errors.Is(err, repository.ErrDeleteNotFound) {
				t.Fatalf("repeat delete: %v", err)
			}
			if !global[resource] {
				var other any = int64(2)
				if resource == "users" {
					var uuid string
					_ = sub.QueryRow(ctx, `SELECT uuid::text FROM "user" WHERE id=2`).Scan(&uuid)
					other = uuid
				}
				if err = repo.Delete(ctx, resource, other, 7); !errors.Is(err, repository.ErrDeleteNotFound) {
					t.Fatalf("out-of-scope delete: %v", err)
				}
				if err = sub.QueryRow(ctx, `SELECT is_current FROM `+quoted+` WHERE id=2`).Scan(&current); err != nil || !current {
					t.Fatalf("out-of-scope record modified: %v", err)
				}
			}
		})
	}
	// An accessible enrollment must not grant access to a different enrollment of
	// the same member under an inaccessible scheme.
	if _, err = tx.Exec(ctx, `UPDATE policy_member SET member_id=1 WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if err = repository.NewSoftDeleteRepository(tx).Delete(ctx, "policy-members", int64(2), 7); !errors.Is(err, repository.ErrDeleteNotFound) {
		t.Fatalf("cross-scheme enrollment deletion: %v", err)
	}
	// Exercise real list/count/search queries: deleted matches must never leak
	// through OR search predicates or inflate pagination totals.
	if _, err = tx.Exec(ctx, `UPDATE location SET is_current=FALSE; UPDATE "group" SET is_current=FALSE; UPDATE policy SET is_current=FALSE; UPDATE scheme SET is_current=FALSE`); err != nil {
		t.Fatal(err)
	}
	locations, total, err := repository.NewLocationRepository(tx).ListPage(ctx, 1, 25, "MATCH")
	if err != nil || total != 0 || len(locations) != 0 {
		t.Fatalf("location search: %d %v %v", total, locations, err)
	}
	groups, _, err := repository.NewGroupRepository(tx).List(ctx, 7, model.ListQuery{Page: 1, PageSize: 25})
	if err != nil || len(groups) != 0 {
		t.Fatalf("group list: %v %v", groups, err)
	}
	policies, _, err := repository.NewPolicyRepository(tx).List(ctx, 7, model.ListQuery{Page: 1, PageSize: 25}, 0)
	if err != nil || len(policies) != 0 {
		t.Fatalf("policy list: %v %v", policies, err)
	}
	schemes, total, err := repository.NewSchemeRepository(tx).ListPage(ctx, 7, model.ListQuery{Page: 1, PageSize: 25})
	if err != nil || total != 0 || len(schemes) != 0 {
		t.Fatalf("scheme list: %d %v %v", total, schemes, err)
	}
}

// Sessions end on logout, password change, admin revocation and deactivation.
func TestSessionsCanBeRevoked(t *testing.T) {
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
	var userID int64
	var userUUID pgtype.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,is_active,created_by) VALUES('session-user','x','session-user@example.com','active',TRUE,'test') RETURNING id, uuid`).Scan(&userID, &userUUID); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewAuthRepository(tx)
	status := func(session string) string {
		t.Helper()
		ended, _, err := repo.SessionStatus(ctx, userID, session)
		if err != nil {
			t.Fatal(err)
		}
		return ended
	}
	active := func(session string) bool { t.Helper(); return status(session) == "" }
	const chrome, idle = "Mozilla/5.0 (Windows NT 10.0) Chrome/131.0 Safari/537.36", time.Minute
	signIn := func(expires time.Time, replace bool) (string, *model.ActiveSession) {
		t.Helper()
		id, open, err := repo.CreateSession(ctx, userID, expires, chrome, idle, replace)
		if err != nil {
			t.Fatal(err)
		}
		return id, open
	}
	newSession := func(expires time.Time) string { t.Helper(); id, _ := signIn(expires, true); return id }
	later := time.Now().Add(time.Hour)

	// One open session: a second sign-in is told about it, and replacing it ends it.
	first, open := signIn(later, false)
	if first == "" || open != nil || !active(first) || active("") || active("00000000-0000-0000-0000-000000000000") {
		t.Fatalf("first sign-in: %q %+v", first, open)
	}
	if id, open := signIn(later, false); id != "" || open == nil || open.UserAgent != chrome {
		t.Fatalf("second sign-in should report the open session: %q %+v", id, open)
	}
	second := newSession(later)
	if !active(second) || status(first) != "signed_in_elsewhere" {
		t.Fatalf("replacing sign-in: first is %q", status(first))
	}
	// Sessions past their expiry, or idle longer than a token lasts, do not block.
	expired := newSession(time.Now().Add(-time.Minute))
	if status(expired) != "expired" {
		t.Fatalf("expired session status = %q", status(expired))
	}
	if _, ok, err := repo.SessionExpiry(ctx, userID, expired); err != nil || ok {
		t.Fatalf("expired session expiry ok = %v, %v", ok, err)
	}
	third, open := signIn(later, false)
	if third == "" || open != nil {
		t.Fatalf("sign-in after expiry: %q %+v", third, open)
	}
	if _, err := tx.Exec(ctx, `UPDATE user_session SET last_seen_at = CURRENT_TIMESTAMP - interval '2 minutes' WHERE id::text = $1`, third); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := repo.SessionExpiry(ctx, userID, third); err != nil || !ok {
		t.Fatalf("renewing a live session: %v, %v", ok, err)
	}
	if id, open := signIn(later, false); id != "" || open == nil {
		t.Fatal("renewal must mark the session as in use")
	}
	if _, err := tx.Exec(ctx, `UPDATE user_session SET last_seen_at = CURRENT_TIMESTAMP - interval '2 minutes' WHERE id::text = $1`, third); err != nil {
		t.Fatal(err)
	}
	fourth, open := signIn(later, false)
	if fourth == "" || open != nil {
		t.Fatalf("an idle session must not block: %q %+v", fourth, open)
	}

	// Logout ends the session; a password change has no other session to end.
	if n, err := repo.RevokeSessions(ctx, userID, fourth, false, userID, "logout"); err != nil || n != 1 || status(fourth) != "logout" {
		t.Fatalf("logout revoked %d, %v, status %q", n, err, status(fourth))
	}
	fifth := newSession(later)
	if n, err := repo.RevokeSessions(ctx, userID, fifth, true, userID, "password_changed"); err != nil || n != 0 || !active(fifth) {
		t.Fatalf("password change revoked %d, %v", n, err)
	}
	// An administrator ends it.
	if n, err := repo.RevokeUserSessions(ctx, userUUID, userID, "revoked_by_admin"); err != nil || n != 1 || status(fifth) != "revoked_by_admin" {
		t.Fatalf("admin revoked %d, %v, status %q", n, err, status(fifth))
	}
	var reason string
	// A deactivated account has no active session.
	fourth = newSession(later)
	if _, err := tx.Exec(ctx, `UPDATE "user" SET is_active = FALSE WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if status(fourth) != "account_inactive" {
		t.Fatal("a deactivated account must not keep a session")
	}
	// Reactivating the account does not bring the session back.
	if _, err := tx.Exec(ctx, `UPDATE "user" SET is_active = TRUE WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if active(fourth) {
		t.Fatal("a session ended by deactivation must stay ended")
	}
	if err := tx.QueryRow(ctx, `SELECT revoke_reason FROM user_session WHERE id::text = $1`, fourth).Scan(&reason); err != nil || reason != "account_deactivated" {
		t.Fatalf("reason = %q, %v", reason, err)
	}
	// Other updates leave sessions alone.
	fifth = newSession(later)
	if _, err := tx.Exec(ctx, `UPDATE "user" SET phone_number = '+256700000001' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if !active(fifth) {
		t.Fatal("a profile update must not end sessions")
	}
}
