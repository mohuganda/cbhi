package repository_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test: all fixtures are temporary and rolled back.
func TestGroupOrganisationHierarchy(t *testing.T) {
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
	// Units 1 > 2, 3 > 4 (under 2), 5 (under 3); users 101 national, 102 region 2, 103 facilities 4 and 5, 104 none.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,org_unit_name text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE user_organization(id bigserial,user_id bigint,organisation_unit_id bigint,is_primary boolean,status text,effective_from date,effective_to date);
 CREATE TEMP TABLE group_type(id bigint,type_name text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE role(id bigint,is_current boolean DEFAULT TRUE, status text DEFAULT 'ACTIVE');
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 INSERT INTO role(id) VALUES(1);
 INSERT INTO user_role VALUES(101,1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(102,1,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
  (103,1,4,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(103,1,5,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);
 CREATE TEMP TABLE "group" (LIKE public."group" INCLUDING DEFAULTS INCLUDING IDENTITY);
 CREATE TEMP TABLE group_address (LIKE public.group_address INCLUDING DEFAULTS INCLUDING IDENTITY);
 INSERT INTO organisation_unit_hierrachy(id,parent_id,status,org_unit_name) VALUES(1,NULL,'ACTIVE','Country'),(2,1,'ACTIVE','Region A'),(3,1,'ACTIVE','Region B'),(4,2,'ACTIVE','Facility A'),(5,3,'ACTIVE','Facility B');
 INSERT INTO user_organization(user_id,organisation_unit_id,is_primary,status,effective_from) VALUES
 (101,1,TRUE,'ACTIVE',CURRENT_DATE),(102,2,TRUE,'ACTIVE',CURRENT_DATE),(103,4,TRUE,'ACTIVE',CURRENT_DATE),(103,5,FALSE,'ACTIVE',CURRENT_DATE);
 INSERT INTO group_type VALUES(1,'Community Group');
 INSERT INTO "group"(group_number,group_name,group_type_id,status,created_by,organisation_unit_id) VALUES
 ('G-FAC-A','Facility A group',1,'active','test',4),('G-FAC-B','Facility B group',1,'active','test',5),('G-NATIONAL','National group',1,'active','test',1);`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewGroupRepository(tx)
	numbers := func(user int64) []string {
		groups, err := repo.List(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, g := range groups {
			out = append(out, g.GroupNumber)
		}
		sort.Strings(out)
		return out
	}
	for _, tc := range []struct {
		name string
		user int64
		want []string
	}{
		{"national sees every group", 101, []string{"G-FAC-A", "G-FAC-B", "G-NATIONAL"}},
		{"region sees its facilities", 102, []string{"G-FAC-A"}},
		{"facility user sees groups of every assigned unit", 103, []string{"G-FAC-A", "G-FAC-B"}},
		{"unassigned user sees nothing", 104, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := numbers(tc.user)
			if len(got) != len(tc.want) {
				t.Fatalf("groups = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("groups = %v, want %v", got, tc.want)
				}
			}
			for _, number := range []string{"G-FAC-A", "G-FAC-B", "G-NATIONAL"} {
				want := false
				for _, w := range tc.want {
					want = want || w == number
				}
				if allowed, err := repo.CanAccessGroup(ctx, tc.user, number); err != nil || allowed != want {
					t.Fatalf("CanAccessGroup(%d, %s) = %v (%v), want %v", tc.user, number, allowed, err, want)
				}
			}
		})
	}

	// Updating a group outside the hierarchy reports it as not found.
	var facilityB int64
	if err := tx.QueryRow(ctx, `SELECT id FROM "group" WHERE group_number='G-FAC-B'`).Scan(&facilityB); err != nil {
		t.Fatal(err)
	}
	updatedBy := "region-a"
	update := &model.Group{ID: facilityB, GroupNumber: "G-FAC-B", GroupName: "Renamed", Status: "active", IsCurrent: true, UpdatedBy: &updatedBy}
	if _, err := repo.Update(ctx, 102, update, "Community Group"); !errors.Is(err, repository.ErrGroupNotFound) {
		t.Fatalf("out-of-scope update: %v, want ErrGroupNotFound", err)
	}
	if _, err := repo.Update(ctx, 101, update, "Community Group"); err != nil {
		t.Fatalf("national update: %v", err)
	}

	// Deleting follows the same scope.
	deleter := repository.NewSoftDeleteRepository(tx)
	if err := deleter.Delete(ctx, "groups", facilityB, 102); !errors.Is(err, repository.ErrDeleteNotFound) {
		t.Fatalf("out-of-scope delete: %v, want ErrDeleteNotFound", err)
	}
	if err := deleter.Delete(ctx, "groups", facilityB, 103); err != nil {
		t.Fatalf("in-scope delete: %v", err)
	}

	// New groups take the creator's primary unit.
	register := func(user int64, number string) (*model.Group, error) {
		return repo.Register(ctx, &model.GroupRegistration{
			CreatorUserID: user, GroupType: "Community Group",
			Group:   model.Group{GroupNumber: number, GroupName: number, Status: "active", CreatedBy: "test", IsCurrent: true},
			Address: model.GroupAddress{IsPrimary: true, Status: "active", EffectiveStartDate: time.Now()},
		})
	}
	created, err := register(103, "G-NEW")
	if err != nil {
		t.Fatal(err)
	}
	if created.OrganisationUnitID == nil || *created.OrganisationUnitID != 4 {
		t.Fatalf("owner unit = %v, want the creator's primary unit 4", created.OrganisationUnitID)
	}
	if _, err := register(104, "G-ORPHAN"); !errors.Is(err, repository.ErrNoOrganisationUnit) {
		t.Fatalf("creator without unit: %v, want ErrNoOrganisationUnit", err)
	}
}

// Opt-in PostgreSQL test: organisations are listed through their owning unit.
func TestOrganisationScope(t *testing.T) {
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
	// Country 1 > regions 2, 3. User 101 national, 102 at region 2.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,org_unit_name text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE role(id bigint,is_current boolean DEFAULT TRUE, status text DEFAULT 'ACTIVE');
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 CREATE TEMP TABLE organisation_type(id bigint,name text);
 CREATE TEMP TABLE organization (LIKE public.organization INCLUDING DEFAULTS INCLUDING IDENTITY);
 INSERT INTO organisation_unit_hierrachy(id,parent_id,status) VALUES(1,NULL,'ACTIVE'),(2,1,'ACTIVE'),(3,1,'ACTIVE');
 INSERT INTO role(id) VALUES(1);
 INSERT INTO user_role VALUES(101,1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(102,1,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);
 INSERT INTO organisation_type VALUES(2,'Healthcare Provider');
 INSERT INTO organization(code,name,type_id,created_by,organisation_unit_id) VALUES('A','In region A',2,'test',2),('B','In region B',2,'test',3),('N','National',2,'test',1);`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewOrganisationRepository(tx)
	// The region user cannot move an organisation outside their scope; the national user can.
	var regionB int64
	if err := tx.QueryRow(ctx, `SELECT id FROM organization WHERE code = 'B'`).Scan(&regionB); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetUnit(ctx, 102, regionB, 2, "test"); !errors.Is(err, repository.ErrOrganisationNotFound) {
		t.Fatalf("region user moving an organisation from another region: %v", err)
	}
	if err := repo.SetUnit(ctx, 101, regionB, 2, "test"); err != nil {
		t.Fatalf("national move: %v", err)
	}
	for user, want := range map[int64][]string{101: {"A", "B", "N"}, 102: {"A", "B"}, 103: {}} {
		items, total, err := repo.ListPage(ctx, user, 1, 25)
		if err != nil {
			t.Fatal(err)
		}
		codes := []string{}
		for _, item := range items {
			codes = append(codes, item.Code)
		}
		sort.Strings(codes)
		if !reflect.DeepEqual(codes, want) || total != int64(len(want)) {
			t.Fatalf("user %d: got %v (total %d), want %v", user, codes, total, want)
		}
	}
}
