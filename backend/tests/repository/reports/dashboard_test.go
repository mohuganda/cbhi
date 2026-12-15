package reports_test

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/repository/reports"
	"os"
	"slices"
	"testing"
)

// Temporary fixtures isolate reporting checks from application data.
func TestDashboardScopeAndDeduplication(t *testing.T) {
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
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,org_unit_uid text,org_unit_name text,hierarchy_level int,parent_id bigint,status text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE user_organization(user_id bigint,organisation_unit_id bigint,status text,effective_from date,effective_to date);
 CREATE TEMP TABLE member(id bigint,status text,deceased boolean,created_by text,created_at timestamp,is_current boolean DEFAULT TRUE,date_of_birth date,gender text,level_of_education text);
 CREATE TEMP TABLE "user"(id bigint,username text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE scheme(id bigint,organisation_unit_id bigint,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy(id bigint,scheme_id bigint,status text,effective_date date,expiry_date date,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE policy_member(id bigint,member_id bigint,policy_id bigint,status text,effective_date date,expiry_date date,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE service_encounter(id bigint,policy_member_id bigint,status text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE service_utilization(encounter_id bigint,covered_amount numeric,service_date date,status text,is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE premium_invoice(id bigint,principal_policy_member_id bigint);
 CREATE TEMP TABLE premium_payment(premium_invoice_id bigint,payment_amount numeric,payment_status text,payment_date timestamp);
 INSERT INTO organisation_unit_hierrachy(id,org_unit_uid,org_unit_name,hierarchy_level,parent_id,status) VALUES (1,'country','Uganda',1,NULL,'ACTIVE'),(2,'region','Region',2,1,'ACTIVE'),(3,'facility-a','Facility A',6,2,'ACTIVE'),(4,'facility-b','Facility B',6,1,'ACTIVE');
 INSERT INTO user_organization VALUES (10,3,'ACTIVE',CURRENT_DATE,NULL),(11,1,'ACTIVE',CURRENT_DATE,NULL),(11,3,'ACTIVE',CURRENT_DATE,NULL);
 INSERT INTO member(id,status,deceased) VALUES(1,'active',FALSE),(2,'active',FALSE);
 INSERT INTO "user"(id,username) VALUES(10,'registrar-a'),(12,'registrar-b');
 INSERT INTO user_organization VALUES(12,4,'ACTIVE',CURRENT_DATE,NULL);
 INSERT INTO member(id,status,deceased,created_by,created_at) VALUES(3,'active',FALSE,'registrar-a','2026-02-01'),(4,'active',FALSE,'registrar-b','2026-02-01'),(5,'active',FALSE,'registrar-a','2026-03-01');
 UPDATE member SET date_of_birth='2000-02-29',gender='female',level_of_education='primary' WHERE id=1;
 INSERT INTO scheme(id,organisation_unit_id) VALUES(1,3),(2,4);
 INSERT INTO policy(id,scheme_id,status,effective_date) VALUES(1,1,'active','2025-01-01'),(2,2,'active','2025-01-01');
 INSERT INTO policy_member(id,member_id,policy_id,status,effective_date,expiry_date) VALUES(1,1,1,'active','2025-12-01','2026-01-31'),(2,1,1,'active','2026-02-01',NULL),(3,2,2,'active','2026-01-01',NULL),(4,1,2,'active','2026-01-01',NULL);
 INSERT INTO service_encounter(id,policy_member_id,status) VALUES(1,2,'COMPLETED'),(2,4,'COMPLETED');
 INSERT INTO service_utilization(encounter_id,covered_amount,service_date,status) VALUES(1,20,'2026-02-02','ACTIVE'),(1,10,'2026-02-03','ACTIVE'),(1,99,'2026-02-03','CANCELLED'),(2,1000,'2026-02-02','ACTIVE');
 INSERT INTO premium_invoice VALUES(1,2),(2,4);
 INSERT INTO premium_payment VALUES(1,100,'COMPLETED','2026-02-01'),(1,200,'PENDING','2026-02-01'),(2,1000,'COMPLETED','2026-02-01');`)
	if err != nil {
		t.Fatal(err)
	}
	hierarchy, err := reports.DashboardHierarchy(ctx, tx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hierarchy) != 3 {
		t.Fatalf("expected facility and its ancestors only, got %v", hierarchy)
	}
	rows, err := reports.Dashboard(ctx, tx, 10, "2026-01-01", "2026-02-28")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("unexpected report %v", rows)
	}
	r := rows[0]
	if r.UnitID != 3 || r.Registered != 2 || r.Enrolled != 1 || r.Active != 1 || r.Users != 1 || r.Premiums != 100 || r.ServiceCosts != 30 || r.Cohort != 1 || r.Retained != 1 {
		t.Fatalf("incorrect aggregates: %+v", r)
	}
	var demographics []struct {
		Dimension string
		Label     string
		Count     int64
	}
	if err := json.Unmarshal(r.Demographics, &demographics); err != nil {
		t.Fatal(err)
	}
	counts := make(map[string]int64)
	for _, bucket := range demographics {
		counts[bucket.Dimension+":"+bucket.Label] = bucket.Count
	}
	for _, key := range []string{"age:25–29", "gender:Female", "education:Primary", "age:Unknown", "gender:Unknown", "education:Unknown"} {
		if counts[key] != 1 {
			t.Fatalf("incorrect scoped/deduplicated demographics for %s: %v", key, counts)
		}
	}
	var trend []struct {
		Month    string
		Enrolled int
	}
	if err := json.Unmarshal(r.Trend, &trend); err != nil || len(trend) != 2 || trend[0].Enrolled != 1 || trend[1].Enrolled != 1 {
		t.Fatalf("incorrect monthly trend: %s (%v)", r.Trend, err)
	}
	rows, err = reports.Dashboard(ctx, tx, 11, "2026-01-01", "2026-02-28")
	if err != nil {
		t.Fatal(err)
	}
	var enrolled, registered int64
	for _, row := range rows {
		enrolled += row.Enrolled
		registered += row.Registered
	}
	if registered != 4 {
		t.Fatalf("incorrect scoped registrations: %d", registered)
	}
	if enrolled != 2 {
		t.Fatalf("overlapping assignments or multiple policies duplicated members: %d", enrolled)
	}
	rows, err = reports.Dashboard(ctx, tx, 99, "2026-01-01", "2026-02-28")
	if err != nil || len(rows) != 0 {
		t.Fatalf("unassigned user report: %v %v", rows, err)
	}
	// Exercise membership reporting against the same isolated access fixtures.
	_, err = tx.Exec(ctx, `ALTER TABLE member ADD number text DEFAULT 'M', ADD first_name text DEFAULT 'Test', ADD last_name text DEFAULT 'Member';
 ALTER TABLE scheme ADD name text DEFAULT 'Scheme', ADD scheme_code text DEFAULT 'SCH', ADD affiliation text DEFAULT 'UPMB', ADD level_of_care text DEFAULT 'HCIV';
 ALTER TABLE policy_member ADD principal_policy_member_id bigint, ADD is_principal boolean DEFAULT TRUE;
 CREATE TEMP TABLE "group"(id bigint,group_name text,is_current boolean,organisation_unit_id bigint);
 INSERT INTO "group" VALUES (1,'First',TRUE,3),(2,'Second',TRUE,3),(3,'Deleted',FALSE,3),(4,'Unassigned',TRUE,NULL);
 INSERT INTO user_organization VALUES (10,3,'ACTIVE',CURRENT_DATE,NULL),(10,2,'ACTIVE',CURRENT_DATE-2,CURRENT_DATE-1),(13,2,'ACTIVE',CURRENT_DATE,NULL);
 CREATE TEMP TABLE group_member(group_id bigint,member_id bigint,is_current boolean,join_date date,exit_date date,
 id bigserial, created_at timestamp DEFAULT '2020-01-01', updated_by text, member_role text DEFAULT 'member', membership_number text);
 CREATE TEMP TABLE access_audit_log(table_name text,record_id bigint,operation text,occurred_at timestamptz,before jsonb,after jsonb);
 UPDATE policy_member SET status='inactive' WHERE id=1;
 UPDATE member SET deceased=TRUE, number='UG070123-01' WHERE id=1;`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		userID int64
		want   []reports.DashboardUnitCount
	}{
		{10, []reports.DashboardUnitCount{{UnitID: 3, Count: 2}}},
		{11, nil},
		{12, []reports.DashboardUnitCount{{UnitID: 4, Count: 0}}},
		{13, nil},
		{99, nil},
	} {
		groups, err := reports.DashboardFacilityGroups(ctx, tx, tc.userID)
		if err != nil || !slices.Equal(groups, tc.want) {
			t.Fatalf("user %d: facility groups = %v, want %v, error %v", tc.userID, groups, tc.want, err)
		}
	}
	membership, err := reports.MembershipReport(ctx, tx, 10)
	if err != nil {
		t.Fatal(err)
	}
	var members []struct {
		Level     string `json:"facility_type"`
		Scheme    string `json:"scheme"`
		MemberID  int64  `json:"member_id"`
		Status    string `json:"status"`
		Household string `json:"household_id"`
	}
	if err := json.Unmarshal(membership, &members); err != nil {
		t.Fatal(err)
	}
	if len(members) != 4 {
		t.Fatalf("expected two enrollments and two registrations, got %s", membership)
	}
	for _, member := range members {
		expectedLevel := ""
		if member.Scheme != "" {
			expectedLevel = "HCIV"
		}
		if member.Level != expectedLevel {
			t.Fatalf("expected level %q, got %q", expectedLevel, member.Level)
		}
		if member.MemberID == 2 || member.MemberID == 4 {
			t.Fatalf("out of scope member: %s", membership)
		}
		if member.MemberID == 1 && (member.Status != "Deceased" || member.Household != "UG070123") {
			t.Fatalf("incorrect deceased household: %s", membership)
		}
	}
	membership, err = reports.MembershipReport(ctx, tx, 99)
	if err != nil || string(membership) != "[]" {
		t.Fatalf("unassigned membership report: %s %v", membership, err)
	}

}
