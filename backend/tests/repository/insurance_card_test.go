package repository_test

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"os"
	"testing"
)

func TestInsuranceCardScopeAndPrincipal(t *testing.T) {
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
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,status text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE role(id bigint,is_current boolean, status text DEFAULT 'ACTIVE');
 CREATE TEMP TABLE user_role(user_id bigint,role_id bigint,organisation_unit_id bigint,effective_start_date timestamp,effective_end_date timestamp);
 CREATE TEMP TABLE member(id bigint,number text,first_name text,last_name text,status text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE scheme(id bigint,name text,organisation_unit_id bigint,status text,is_active boolean,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy(id bigint,name text,scheme_id bigint,status text,effective_date date,expiry_date date,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy_member(id bigint,member_id bigint,policy_id bigint,organisation_unit_id bigint,is_principal boolean,principal_policy_member_id bigint,status text,effective_date date,expiry_date date,is_current boolean DEFAULT TRUE);
 INSERT INTO organisation_unit_hierrachy VALUES(1,NULL,'ACTIVE'),(2,1,'ACTIVE'),(3,NULL,'ACTIVE');
 INSERT INTO role VALUES(1,TRUE);
 INSERT INTO user_role VALUES(10,1,1,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL),(11,1,3,CURRENT_TIMESTAMP-INTERVAL '1 day',NULL);
 INSERT INTO member VALUES(1,'TEST-A','Principal','Person','active'),(2,'TEST-C','Insured','Child','active');
 INSERT INTO scheme VALUES(1,'Test Scheme',2,'ACTIVE',TRUE);
 INSERT INTO policy VALUES(1,'Family Package',1,'ACTIVE',CURRENT_DATE-30,NULL);
 INSERT INTO policy_member VALUES(1,1,1,2,TRUE,NULL,'active',CURRENT_DATE-10,NULL),(2,2,1,2,FALSE,1,'active',CURRENT_DATE-10,NULL);`)
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.NewMemberRepository(tx)
	card, err := repo.InsuranceCard(ctx, 10, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if card.MemberNumber != "TEST-C" || card.InsuredName != "Insured Child" || card.PrincipalName != "Principal Person" || card.SchemeName != "Test Scheme" || card.PackageName != "Family Package" {
		t.Fatalf("incorrect card: %+v", card)
	}
	card, err = repo.InsuranceCard(ctx, 10, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if card.PrincipalName != card.InsuredName {
		t.Fatal("principal should insure themselves")
	}
	for _, args := range [][3]int64{{11, 2, 1}, {10, 2, 99}, {999, 2, 1}} {
		if _, err := repo.InsuranceCard(ctx, args[0], args[1], args[2]); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("card outside scope: %v", err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE policy_member SET expiry_date=CURRENT_DATE-1 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.InsuranceCard(ctx, 10, 2, 1); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expired principal coverage: %v", err)
	}
}
