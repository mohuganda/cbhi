package repository_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test: all fixtures are temporary and rolled back.
func TestUserManagementScope(t *testing.T) {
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
	// Country 1 > regions 2, 3 > facilities 4 (under 2) and 5 (under 3).
	// Administrators: 101 national, 102 region 2, 103 facility 4, 107 IMIS
	// Administrator posted at facility 4. Targets: 201 at facility 4, 202 at
	// facility 5, 203 never assigned, 204 with only an expired assignment.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,org_unit_name text,hierarchy_level int,org_unit_uid text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE user_organization(user_id bigint,organisation_unit_id bigint,status text,effective_from date,effective_to date);
 CREATE TEMP TABLE role(id bigint,role_code text,role_name text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 CREATE TEMP TABLE "user"(id bigint,uuid uuid DEFAULT gen_random_uuid(),is_current boolean DEFAULT TRUE);
 INSERT INTO organisation_unit_hierrachy(id,parent_id,status,org_unit_name) VALUES(1,NULL,'ACTIVE','Country'),(2,1,'ACTIVE','Region A'),(3,1,'ACTIVE','Region B'),(4,2,'ACTIVE','Facility A'),(5,3,'ACTIVE','Facility B');
 INSERT INTO "user"(id) VALUES(101),(102),(103),(107),(201),(202),(203),(204);
 INSERT INTO user_organization VALUES(101,1,'ACTIVE',CURRENT_DATE,NULL),(102,2,'ACTIVE',CURRENT_DATE,NULL),(103,4,'ACTIVE',CURRENT_DATE,NULL),(107,4,'ACTIVE',CURRENT_DATE,NULL),
 (201,4,'ACTIVE',CURRENT_DATE,NULL),(202,5,'ACTIVE',CURRENT_DATE,NULL),(204,4,'ACTIVE',CURRENT_DATE-10,CURRENT_DATE-1);
 INSERT INTO role VALUES(1,'IMIS_ADMINISTRATOR','IMIS Administrator');
 INSERT INTO user_role VALUES(107,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewOrganisationRepository(tx)
	uuidOf := func(id int64) pgtype.UUID {
		var uuid pgtype.UUID
		if err := tx.QueryRow(ctx, `SELECT uuid FROM "user" WHERE id=$1`, id).Scan(&uuid); err != nil {
			t.Fatal(err)
		}
		return uuid
	}
	for _, tc := range []struct {
		name  string
		admin int64
		want  map[int64]bool
	}{
		{"national manages everyone, including unassigned users", 101, map[int64]bool{201: true, 202: true, 203: true, 204: true}},
		{"region manages users in its facilities only", 102, map[int64]bool{201: true}},
		{"facility manages its own users only", 103, map[int64]bool{201: true}},
		{"IMIS administrator has national scope", 107, map[int64]bool{201: true, 202: true, 203: true, 204: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ids, err := repo.ManageableUserIDs(ctx, tc.admin)
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range []int64{201, 202, 203, 204} {
				allowed, err := repo.CanManageUser(ctx, tc.admin, uuidOf(target))
				if err != nil {
					t.Fatal(err)
				}
				if allowed != tc.want[target] || ids[target] != tc.want[target] {
					t.Fatalf("user %d: CanManageUser=%v listed=%v, want %v", target, allowed, ids[target], tc.want[target])
				}
			}
		})
	}
}
