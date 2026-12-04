package reports_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/repository/reports"
)

func TestServiceUtilizationScopeAndCosts(t *testing.T) {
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
	_, err = tx.Exec(ctx, `
 CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,org_unit_name text,status text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE user_organization(user_id bigint,organisation_unit_id bigint,status text,effective_from date,effective_to date);
 CREATE TEMP TABLE member(id bigint,number text,gender text,date_of_birth date);
 CREATE TEMP TABLE policy_member(id bigint,member_id bigint,policy_id bigint);
 CREATE TEMP TABLE policy(id bigint,scheme_id bigint);
 CREATE TEMP TABLE scheme(id bigint,name text);
 CREATE TEMP TABLE provider(id bigint,organisation_unit_id bigint);
 CREATE TEMP TABLE service(id bigint,service_type text);
 CREATE TEMP TABLE "group"(id bigint,group_name text,is_current boolean);
 CREATE TEMP TABLE group_member(group_id bigint,member_id bigint,is_current boolean,join_date date,exit_date date);
 CREATE TEMP TABLE service_encounter(id bigint,policy_member_id bigint,provider_id bigint,encounter_type text,status text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE service_utilization(id bigint,encounter_id bigint,service_id bigint,service_date date,total_amount numeric,status text,is_current boolean DEFAULT TRUE,organisation_unit_id bigint);
 INSERT INTO organisation_unit_hierrachy VALUES(1,NULL,'Facility A','ACTIVE',TRUE),(2,NULL,'Facility B','ACTIVE',TRUE);
 INSERT INTO user_organization VALUES(10,1,'ACTIVE',CURRENT_DATE,NULL),(10,1,'ACTIVE',CURRENT_DATE,NULL);
 INSERT INTO member VALUES(1,'M001','female','2000-02-15');
 INSERT INTO policy_member VALUES(1,1,1);
 INSERT INTO policy VALUES(1,1);
 INSERT INTO scheme VALUES(1,'Scheme');
 INSERT INTO provider VALUES(1,1),(2,2);
 INSERT INTO service VALUES(1,'Preventive');
 INSERT INTO service_encounter VALUES(1,1,1,'OUTPATIENT','COMPLETED',TRUE),(2,1,2,'INPATIENT','COMPLETED',TRUE),(3,1,1,'OUTPATIENT','IN_PROGRESS',TRUE);
 INSERT INTO service_utilization VALUES(1,1,1,'2026-02-14',120,'RECORDED',TRUE),(2,1,1,'2026-02-28',80,'RECORDED',TRUE),(3,1,1,'2026-02-20',999,'CANCELLED',TRUE),(4,2,1,'2026-02-20',999,'RECORDED',TRUE),(5,3,1,'2026-02-20',999,'RECORDED',TRUE),(6,1,1,'2026-03-01',999,'RECORDED',TRUE);
 UPDATE service_utilization u SET organisation_unit_id=p.organisation_unit_id FROM service_encounter e JOIN provider p ON p.id=e.provider_id WHERE e.id=u.encounter_id;
 `)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, roleScopeFixture); err != nil {
		t.Fatal(err)
	}
	result, err := reports.ServiceUtilization(ctx, tx, 10, "2026-02-01", "2026-02-28")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ID        int
		Age       int
		Cost      float64 `json:"treatment_cost"`
		Type      string  `json:"service_type"`
		Diagnosis *string
		Referral  *string
	}
	if err := json.Unmarshal(result, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].ID != 2 || rows[0].Age != 26 || rows[1].Age != 25 || rows[0].Cost+rows[1].Cost != 200 || rows[0].Type != "OPD" || rows[0].Diagnosis != nil || rows[0].Referral != nil {
		t.Fatalf("unexpected rows: %s", result)
	}
	result, err = reports.ServiceUtilization(ctx, tx, 99, "2026-02-01", "2026-02-28")
	if err != nil || string(result) != "[]" {
		t.Fatalf("unassigned user: %s, %v", result, err)
	}
}
