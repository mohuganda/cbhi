package repository_test

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test: all fixtures are temporary and rolled back.
func TestListActivePrivilegeCodes(t *testing.T) {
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
	// Only MEMBER_VIEW (role 1) and SCHEME_VIEW (role 3) are in effect; user 2's assignment ended.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE privilege(id bigint,privilege_code text,status text);
 CREATE TEMP TABLE role(id bigint,is_current boolean, status text DEFAULT 'ACTIVE');
 CREATE TEMP TABLE role_privilege(role_id bigint,privilege_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 INSERT INTO privilege VALUES(1,'MEMBER_VIEW','ACTIVE'),(2,'GROUP_VIEW','ACTIVE'),(3,'CLAIM_VIEW','ACTIVE'),(4,'USER_VIEW','INACTIVE'),(5,'REPORT_VIEW','ACTIVE'),(6,'SCHEME_VIEW','active');
 INSERT INTO role VALUES(1,TRUE),(2,FALSE),(3,TRUE);
 INSERT INTO role_privilege VALUES
 (1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
 (1,2,CURRENT_TIMESTAMP-INTERVAL '2 days',CURRENT_TIMESTAMP-INTERVAL '1 day'),
 (1,3,CURRENT_TIMESTAMP+INTERVAL '1 day',NULL),
 (1,4,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
 (2,5,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
 (3,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
 (3,6,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);
 INSERT INTO user_role VALUES
 (1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(1,2,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(1,3,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),
 (2,1,CURRENT_TIMESTAMP-INTERVAL '2 days',CURRENT_TIMESTAMP-INTERVAL '1 day');`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewAuthRepository(tx)
	for user, want := range map[int64][]string{
		1: {"MEMBER_VIEW", "SCHEME_VIEW"},
		2: {},
		3: {},
	} {
		got, err := repo.ListActivePrivilegeCodes(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("user %d privileges = %v, want %v", user, got, want)
		}
	}
}
