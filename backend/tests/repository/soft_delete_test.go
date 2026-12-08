package repository_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Uses temporary tables that shadow the real ones, rolled back at the end.
func TestSoftDeletePostgres(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL to run PostgreSQL fixtures")
	}
	url := os.Getenv("DATABASE_URL")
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
   organisation_unit_id bigint, group_id bigint, scheme_id bigint, policy_id bigint, member_id bigint, policy_member_id bigint, provider_id bigint, encounter_id bigint,
   parent_id bigint, org_unit_name text DEFAULT 'Unit', role_name text DEFAULT 'Role', role_code text DEFAULT 'ROLE', group_number text, group_name text, group_type_id bigint,
   registration_date date, registration_number text, phone_number text, email text, created_at timestamp DEFAULT CURRENT_TIMESTAMP,
   created_by text DEFAULT 'tester', updated_at timestamp DEFAULT CURRENT_TIMESTAMP, updated_by text,
   code text DEFAULT 'MATCH', country text DEFAULT 'Uganda', sub_region text, district text, county text, subcounty text,
   division text, parish text, village text, scheme_code text, name text, scheme_type text, description text,
   start_date date, end_date date, is_active boolean DEFAULT TRUE, policy_code text, effective_date date, expiry_date date,
   premium_amount numeric, payment_frequency text, max_dependants integer,
   total_members integer, male_members integer, female_members integer,
   is_current boolean NOT NULL DEFAULT TRUE
  )`)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO `+pgx.Identifier{table}.Sanitize()+`(id,organisation_unit_id,group_id,scheme_id,policy_id,member_id,policy_member_id,provider_id,encounter_id) VALUES(1,1,1,1,1,1,1,1,1),(2,2,2,2,2,2,2,2,2)`)
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE user_organization(user_id bigint,organisation_unit_id bigint,status text,effective_from date,effective_to date);
 INSERT INTO user_organization VALUES(7,1,'ACTIVE',CURRENT_DATE,NULL),(1,1,'ACTIVE',CURRENT_DATE,NULL),(2,2,'ACTIVE',CURRENT_DATE,NULL);
 -- Scope comes from role assignments at units: the actor holds role 1 at unit 1.
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 INSERT INTO user_role VALUES(7,1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	global := map[string]bool{"groups": true, "group-types": true, "organisation-types": true, "locations": true, "services": true, "roles": true, "relationship-types": true}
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
	// A member in scope does not open a group membership in a group owned elsewhere.
	if _, err = tx.Exec(ctx, `UPDATE group_member SET member_id=1 WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if err = repository.NewSoftDeleteRepository(tx).Delete(ctx, "group-members", int64(2), 7); !errors.Is(err, repository.ErrDeleteNotFound) {
		t.Fatalf("group membership in an out-of-scope group: %v", err)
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
	groups, err := repository.NewGroupRepository(tx).List(ctx, 7)
	if err != nil || len(groups) != 0 {
		t.Fatalf("group list: %v %v", groups, err)
	}
	policies, err := repository.NewPolicyRepository(tx).List(ctx, 7)
	if err != nil || len(policies) != 0 {
		t.Fatalf("policy list: %v %v", policies, err)
	}
	schemes, total, err := repository.NewSchemeRepository(tx).ListPage(ctx, 7, 1, 25)
	if err != nil || total != 0 || len(schemes) != 0 {
		t.Fatalf("scheme list: %d %v %v", total, schemes, err)
	}
}
