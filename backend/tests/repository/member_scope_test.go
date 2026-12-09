package repository_test

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"os"
	"reflect"
	"sort"
	"testing"
)

// Opt-in PostgreSQL test: all fixtures are temporary and rolled back.
func TestMemberOrganisationHierarchy(t *testing.T) {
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
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE member AS SELECT * FROM public.member WITH NO DATA;
 CREATE TEMP TABLE group_member AS SELECT * FROM public.group_member WITH NO DATA;
 CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,org_unit_name text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE user_organization(user_id bigint,organisation_unit_id bigint,status text,effective_from date,effective_to date);
 CREATE TEMP TABLE scheme(id bigint,organisation_unit_id bigint,name text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy(id bigint,scheme_id bigint,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy_member(id bigint,member_id bigint,policy_id bigint,status text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE "user"(id bigint,username text,is_current boolean);
 INSERT INTO "user" VALUES(201,'registrar-a',TRUE),(202,'registrar-b',TRUE);
 INSERT INTO organisation_unit_hierrachy(id,parent_id,status,org_unit_name) VALUES(1,NULL,'ACTIVE','Country'),(2,1,'ACTIVE','Region A'),(3,1,'ACTIVE','Region B'),(4,2,'ACTIVE','Facility A'),(5,3,'ACTIVE','Facility B'),(6,2,'INACTIVE','Inactive facility');
 INSERT INTO user_organization VALUES(101,1,'ACTIVE',CURRENT_DATE,NULL),(102,2,'ACTIVE',CURRENT_DATE,NULL),(103,4,'ACTIVE',CURRENT_DATE,NULL),(104,2,'ACTIVE',CURRENT_DATE,NULL),(104,4,'ACTIVE',CURRENT_DATE,NULL),(105,1,'ACTIVE',CURRENT_DATE-10,CURRENT_DATE-1),(201,4,'ACTIVE',CURRENT_DATE,NULL),(202,5,'ACTIVE',CURRENT_DATE,NULL);
 INSERT INTO scheme(id,organisation_unit_id,name) VALUES(1,4,'Scheme A'),(2,5,'Scheme B'),(3,6,'Inactive facility scheme');
 INSERT INTO policy(id,scheme_id) VALUES(1,1),(2,2),(3,3);
 INSERT INTO member(id,uuid,number,first_name,last_name,date_of_birth,deceased,status,is_current,created_at,created_by,updated_at) VALUES
 (1,gen_random_uuid(),'TEST-A','Alice','Test','2000-01-01',FALSE,'active',TRUE,CURRENT_TIMESTAMP,'test',CURRENT_TIMESTAMP),
 (2,gen_random_uuid(),'TEST-B','Bob','Test','2000-01-01',FALSE,'active',TRUE,CURRENT_TIMESTAMP,'test',CURRENT_TIMESTAMP),
 (3,gen_random_uuid(),'TEST-C','Carol','Test','2000-01-01',FALSE,'active',TRUE,CURRENT_TIMESTAMP,'test',CURRENT_TIMESTAMP);
 INSERT INTO policy_member(id,member_id,policy_id,status) VALUES(1,1,1,'active'),(2,2,2,'active'),(3,3,3,'active'),(4,1,1,'active');
 INSERT INTO member(id,uuid,number,first_name,last_name,date_of_birth,deceased,status,is_current,created_at,created_by,updated_at) VALUES
 (4,gen_random_uuid(),NULL,'Unenrolled A','Test','2000-01-01',FALSE,'active',TRUE,CURRENT_TIMESTAMP,'registrar-a',CURRENT_TIMESTAMP),
 (5,gen_random_uuid(),NULL,'Unenrolled B','Test','2000-01-01',FALSE,'active',TRUE,CURRENT_TIMESTAMP,'registrar-b',CURRENT_TIMESTAMP),
 (6,gen_random_uuid(),NULL,'Unknown creator','Test','2000-01-01',FALSE,'active',TRUE,CURRENT_TIMESTAMP,'unknown',CURRENT_TIMESTAMP),
 (7,gen_random_uuid(),NULL,'Inactive enrollment','Test','2000-01-01',FALSE,'active',TRUE,CURRENT_TIMESTAMP,'registrar-a',CURRENT_TIMESTAMP);
 INSERT INTO policy_member(id,member_id,policy_id,status) VALUES(5,7,2,'inactive');`)
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.NewMemberRepository(tx)
	for _, tc := range []struct {
		name string
		user int64
		want []int64
	}{
		{"country", 101, []int64{1, 2, 4, 5}}, {"region", 102, []int64{1, 4}}, {"facility", 103, []int64{1, 4}}, {"overlapping assignments", 104, []int64{1, 4}}, {"expired assignment", 105, []int64{}}, {"no assignment", 106, []int64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			members, err := repo.Search(ctx, repository.MemberSearchFilters{UserID: tc.user})
			if err != nil {
				t.Fatal(err)
			}
			ids := []int64{}
			for _, m := range members {
				ids = append(ids, m.ID)
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			for id := int64(1); id <= 7; id++ {
				expected := false
				for _, visibleID := range tc.want {
					if visibleID == id {
						expected = true
					}
				}
				for _, byNumber := range []bool{false, true} {
					if byNumber && id > 3 {
						continue
					}
					memberID, number := id, ""
					if byNumber {
						memberID = 0
						number = fmt.Sprintf("TEST-%c", 'A'+id-1)
					}
					allowed, err := repo.CanAccessMember(ctx, tc.user, memberID, number)
					if err != nil || allowed != expected {
						t.Fatalf("member %d access = %v, want %v: %v", id, allowed, expected, err)
					}
				}
			}
			if !reflect.DeepEqual(ids, tc.want) {
				t.Fatalf("got %v want %v", ids, tc.want)
			}
		})
	}
	name := "Bob"
	members, err := repo.Search(ctx, repository.MemberSearchFilters{UserID: 102, Name: &name})
	if err != nil || len(members) != 0 {
		t.Fatalf("search must not escape region: %v", err)
	}
}

// Access review scope and flags, and the dormant account job, on temporary tables.
func TestAccessReviewAndDormantAccounts(t *testing.T) {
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
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,org_unit_name text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE user_organization(id bigserial,user_id bigint,organisation_unit_id bigint,status text,effective_from date,effective_to date,is_primary boolean DEFAULT TRUE);
 CREATE TEMP TABLE "user"(id bigint,uuid uuid DEFAULT gen_random_uuid(),username text,first_name text,last_name text,email text,status text DEFAULT 'active',
  is_active boolean DEFAULT TRUE,is_current boolean DEFAULT TRUE,created_at timestamp DEFAULT CURRENT_TIMESTAMP - interval '200 days',updated_by text,updated_at timestamp);
 CREATE TEMP TABLE role(id bigint,role_code text,role_name text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,effective_start_date timestamp DEFAULT CURRENT_TIMESTAMP - interval '1 day',effective_end_date timestamp,
  assigned_at timestamp DEFAULT CURRENT_TIMESTAMP,assigned_by text DEFAULT 'test');
 CREATE TEMP TABLE user_login_activity(user_id bigint PRIMARY KEY,last_login_at timestamptz,tracked_since timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP - interval '200 days');
 INSERT INTO organisation_unit_hierrachy(id,parent_id,status,org_unit_name) VALUES(1,NULL,'ACTIVE','Country'),(2,1,'ACTIVE','Lira'),(3,1,'ACTIVE','Gulu');
 INSERT INTO role VALUES(1,'SCHEME_ADMINISTRATOR','Scheme Administrator'),(2,'SCHEME_USER','Scheme User');
 INSERT INTO "user"(id,username,status,is_active) VALUES(1,'admin','active',TRUE),(2,'idle','active',TRUE),(3,'recent','active',TRUE),(4,'gone','inactive',FALSE),(5,'elsewhere','active',TRUE),(6,'bare','active',TRUE);
 INSERT INTO user_organization(user_id,organisation_unit_id,status,effective_from) VALUES(1,2,'ACTIVE',CURRENT_DATE),(2,2,'ACTIVE',CURRENT_DATE),(3,2,'ACTIVE',CURRENT_DATE),(4,2,'ACTIVE',CURRENT_DATE),(5,3,'ACTIVE',CURRENT_DATE),(6,2,'ACTIVE',CURRENT_DATE);
 INSERT INTO user_role(user_id,role_id) VALUES(1,1),(2,2),(3,2),(4,2),(5,2);
 INSERT INTO user_login_activity(user_id,last_login_at) VALUES(2,CURRENT_TIMESTAMP - interval '120 days'),(3,CURRENT_TIMESTAMP - interval '2 days');`); err != nil {
		t.Fatal(err)
	}
	users := repository.NewUserRepository(tx)
	entries, err := users.AccessReview(ctx, 1, 90)
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string]string{}
	for _, entry := range entries {
		flags[entry.Username] = fmt.Sprint(entry.Flags)
		if entry.OrganisationUnitName != "Lira" {
			t.Errorf("%s unit = %q", entry.Username, entry.OrganisationUnitName)
		}
	}
	want := map[string]string{"admin": "[dormant never_signed_in]", "idle": "[dormant]", "recent": "[]", "gone": "[never_signed_in inactive_with_roles]", "bare": "[dormant never_signed_in no_roles]"}
	if !reflect.DeepEqual(flags, want) {
		t.Fatalf("flags = %v\nwant    %v", flags, want)
	}

	result, err := users.DeactivateDormant(ctx, 90)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(result.Deactivated) != "[idle elsewhere bare]" || fmt.Sprint(result.Kept) != "[admin]" {
		t.Fatalf("deactivated %v, kept %v", result.Deactivated, result.Kept)
	}
	var active int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM "user" WHERE is_active`).Scan(&active); err != nil || active != 2 {
		t.Fatalf("active users = %d (%v), want admin and recent", active, err)
	}
}
