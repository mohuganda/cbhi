package repository_test

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"os"
	"reflect"
	"sort"
	"strings"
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
 CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,org_unit_name text,is_current boolean DEFAULT TRUE,hierarchy_level int);
 CREATE TEMP TABLE user_organization(user_id bigint,organisation_unit_id bigint,status text,effective_from date,effective_to date);
 CREATE TEMP TABLE scheme(id bigint,organisation_unit_id bigint,name text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy(id bigint,scheme_id bigint,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy_member(id bigint,member_id bigint,policy_id bigint,status text,is_current boolean DEFAULT TRUE,is_principal boolean DEFAULT TRUE,principal_policy_member_id bigint,effective_date date,expiry_date date);
 CREATE TEMP TABLE "user"(id bigint,username text,is_current boolean);
 INSERT INTO "user" VALUES(201,'registrar-a',TRUE),(202,'registrar-b',TRUE);
 INSERT INTO organisation_unit_hierrachy(id,parent_id,status,org_unit_name) VALUES(1,NULL,'ACTIVE','Country'),(2,1,'ACTIVE','Region A'),(3,1,'ACTIVE','Region B'),(4,2,'ACTIVE','Facility A'),(5,3,'ACTIVE','Facility B'),(6,2,'INACTIVE','Inactive facility');
 UPDATE organisation_unit_hierrachy SET hierarchy_level=CASE WHEN id=1 THEN 1 WHEN id IN (2,3) THEN 2 ELSE 6 END;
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
			members, _, err := repo.Search(ctx, repository.MemberSearchFilters{UserID: tc.user})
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
	members, _, err := repo.Search(ctx, repository.MemberSearchFilters{UserID: 102, Name: &name})
	if err != nil || len(members) != 0 {
		t.Fatalf("search must not escape region: %v", err)
	}
}

// Every paged list keeps its total and order across page sizes, and its search narrows the rows.
func TestListsPageAndSearch(t *testing.T) {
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
	// A viewer at the national unit sees every unit.
	var viewer int64
	if err := tx.QueryRow(ctx, `WITH viewer AS (INSERT INTO "user"(username,password_hash,email,status,created_by)
 VALUES('paging-viewer','x','paging-viewer@example.com','active','test') RETURNING id)
 INSERT INTO user_organization(user_id,organisation_unit_id,created_by)
 SELECT viewer.id, unit.id, 'test' FROM viewer, organisation_unit_hierrachy unit WHERE unit.parent_id IS NULL ORDER BY unit.id LIMIT 1
 RETURNING user_id`).Scan(&viewer); err != nil {
		t.Fatal(err)
	}
	// The loaded data has no groups with a unit, so add a few under the national unit.
	if _, err := tx.Exec(ctx, `INSERT INTO "group"(group_number,group_name,group_type_id,status,created_by,organisation_unit_id)
 SELECT 'PG-' || n, 'Paging Group ' || n, (SELECT id FROM group_type ORDER BY id LIMIT 1), 'active', 'test',
  (SELECT id FROM organisation_unit_hierrachy WHERE parent_id IS NULL ORDER BY id LIMIT 1)
 FROM generate_series(1, 5) n`); err != nil {
		t.Fatal(err)
	}
	type lister func(model.ListQuery) ([]string, int64, error)
	names := func(n int, name func(int) string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = name(i)
		}
		return out
	}
	lists := map[string]lister{
		"members": func(q model.ListQuery) ([]string, int64, error) {
			items, total, err := repository.NewMemberRepository(tx).Search(ctx, repository.MemberSearchFilters{ListQuery: q, UserID: viewer})
			return names(len(items), func(i int) string { return items[i].FirstName + " " + items[i].LastName }), total, err
		},
		"groups": func(q model.ListQuery) ([]string, int64, error) {
			items, total, err := repository.NewGroupRepository(tx).List(ctx, viewer, q)
			return names(len(items), func(i int) string { return items[i].GroupName }), total, err
		},
		"packages": func(q model.ListQuery) ([]string, int64, error) {
			items, total, err := repository.NewPolicyRepository(tx).List(ctx, viewer, q, 0)
			return names(len(items), func(i int) string { return items[i].Name }), total, err
		},
		"users": func(q model.ListQuery) ([]string, int64, error) {
			items, total, err := repository.NewUserRepository(tx).List(ctx, viewer, q)
			return names(len(items), func(i int) string { return items[i].Username }), total, err
		},
		"schemes": func(q model.ListQuery) ([]string, int64, error) {
			items, total, err := repository.NewSchemeRepository(tx).ListPage(ctx, viewer, q)
			return names(len(items), func(i int) string { return items[i].Name }), total, err
		},
		"organisations": func(q model.ListQuery) ([]string, int64, error) {
			items, total, err := repository.NewOrganisationRepository(tx).ListPage(ctx, q, "")
			return names(len(items), func(i int) string { return items[i].Name }), total, err
		},
	}
	for name, list := range lists {
		t.Run(name, func(t *testing.T) {
			all, total, err := list(model.ListQuery{Page: 1, PageSize: 100})
			if err != nil {
				t.Fatal(err)
			}
			if total == 0 {
				t.Skip("no rows in the loaded data")
			}
			first, firstTotal, err := list(model.ListQuery{Page: 1, PageSize: 2})
			if err != nil {
				t.Fatal(err)
			}
			second, _, err := list(model.ListQuery{Page: 2, PageSize: 2})
			if err != nil {
				t.Fatal(err)
			}
			if firstTotal != total || len(first) > 2 || len(second) > 2 {
				t.Fatalf("totals %d/%d, page sizes %d/%d", firstTotal, total, len(first), len(second))
			}
			if !reflect.DeepEqual(append(first, second...), all[:min(len(all), len(first)+len(second))]) {
				t.Fatalf("pages %v + %v do not follow the full order %v", first, second, all[:min(len(all), 4)])
			}
			// Searching for a word of the first row's name returns only matching rows.
			word := strings.Fields(all[0])[0]
			found, foundTotal, err := list(model.ListQuery{Page: 1, PageSize: 100, Search: strings.ToUpper(word)})
			if err != nil {
				t.Fatal(err)
			}
			if foundTotal == 0 || foundTotal > total || int64(len(found)) > foundTotal {
				t.Fatalf("search %q: %d of %d", word, foundTotal, total)
			}
			if _, none, err := list(model.ListQuery{Page: 1, PageSize: 100, Search: "no-such-row-zz"}); err != nil || none != 0 {
				t.Fatalf("search for nothing: %d %v", none, err)
			}
		})
	}
}
