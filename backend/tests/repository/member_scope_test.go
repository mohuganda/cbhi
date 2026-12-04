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
 CREATE TEMP TABLE policy_member(id bigint,member_id bigint,policy_id bigint,status text,is_principal boolean DEFAULT TRUE,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE "user"(id bigint,username text,is_current boolean);
 CREATE TEMP TABLE role(id bigint,role_code text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 INSERT INTO role(id,role_code) VALUES(1,'IMIS_ADMINISTRATOR'),(2,'SCHEME_ADMINISTRATOR');
 INSERT INTO user_organization VALUES(107,4,'ACTIVE',CURRENT_DATE,NULL),(108,4,'ACTIVE',CURRENT_DATE,NULL),(109,4,'ACTIVE',CURRENT_DATE,NULL);
 INSERT INTO user_role VALUES(107,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(108,1,CURRENT_TIMESTAMP-INTERVAL '2 days',CURRENT_TIMESTAMP-INTERVAL '1 day'),(109,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);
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
 INSERT INTO policy_member(id,member_id,policy_id,status) VALUES(5,7,2,'inactive');
 CREATE TEMP TABLE service_encounter(id bigint,policy_member_id bigint,is_current boolean DEFAULT TRUE);
 INSERT INTO service_encounter(id,policy_member_id,is_current) VALUES(31,1,TRUE),(32,2,TRUE),(33,3,TRUE),(34,1,FALSE),(35,5,TRUE);`)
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
		// IMIS Administrators see every active unit.
		{"facility IMIS administrator", 107, []int64{1, 2, 4, 5}}, {"expired IMIS role", 108, []int64{1, 4}}, {"other role", 109, []int64{1, 4}},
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
			// Encounter 31 is member 1's, 32 member 2's, 33 member 3's, 34 deleted, 35 inactive.
			for encounter, member := range map[int64]int64{31: 1, 32: 2, 33: 3, 34: 0, 35: 7} {
				want := false
				for _, visibleID := range tc.want {
					want = want || (member != 0 && visibleID == member)
				}
				allowed, err := repo.CanAccessEncounter(ctx, tc.user, encounter)
				if err != nil || allowed != want {
					t.Fatalf("encounter %d access = %v, want %v: %v", encounter, allowed, want, err)
				}
			}
		})
	}
	name := "Bob"
	members, err := repo.Search(ctx, repository.MemberSearchFilters{UserID: 102, Name: &name})
	if err != nil || len(members) != 0 {
		t.Fatalf("search must not escape region: %v", err)
	}
}
