package repository_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test: scope comes from role assignments, and only roles granting the route's privilege count.
func TestScopeFollowsRoleAssignments(t *testing.T) {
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
	// Country 1 > region 2 > facility 3, and region 4. User 7 is a clerk (MEMBER_VIEW) at region 2 and an
	// accountant (FINANCIAL_REPORT_VIEW) at region 4; an expired clerk assignment at 1 must not count.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,is_current boolean);
 CREATE TEMP TABLE privilege(id bigint,privilege_code text,status text);
 CREATE TEMP TABLE role(id bigint,is_current boolean);
 CREATE TEMP TABLE role_privilege(role_id bigint,privilege_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 INSERT INTO organisation_unit_hierrachy VALUES(1,NULL,'ACTIVE',TRUE),(2,1,'ACTIVE',TRUE),(3,2,'ACTIVE',TRUE),(4,1,'ACTIVE',TRUE);
 INSERT INTO privilege VALUES(1,'MEMBER_VIEW','ACTIVE'),(2,'FINANCIAL_REPORT_VIEW','ACTIVE');
 INSERT INTO role VALUES(1,TRUE),(2,TRUE);
 INSERT INTO role_privilege VALUES(1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(2,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);
 INSERT INTO user_role VALUES(7,1,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(7,2,4,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
  (7,1,1,CURRENT_TIMESTAMP-INTERVAL '2 days',CURRENT_TIMESTAMP-INTERVAL '1 day');`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewOrganisationRepository(tx)
	cases := []struct {
		privileges []string
		unit       int64
		want       bool
	}{
		{nil, 3, true}, {nil, 4, true}, {nil, 1, false},
		{[]string{"MEMBER_VIEW"}, 3, true}, {[]string{"MEMBER_VIEW"}, 4, false},
		{[]string{"FINANCIAL_REPORT_VIEW"}, 4, true}, {[]string{"FINANCIAL_REPORT_VIEW"}, 3, false},
		{[]string{"CLAIM_VIEW"}, 3, false},
	}
	for _, c := range cases {
		got, err := repo.CanAccessUnit(model.WithScopePrivileges(ctx, c.privileges), 7, c.unit)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("privileges %v unit %d: got %v, want %v", c.privileges, c.unit, got, c.want)
		}
	}
}
