package reports_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/repository/reports"
)

func TestPremiumPaymentsAllocationAndScope(t *testing.T) {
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
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE organisation_unit_hierrachy(id bigint,parent_id bigint,hierarchy_level int,org_unit_name text,status text,is_current boolean,facility_type text,facility_category text,affiliated_bureau text);
 CREATE TEMP TABLE user_organization(user_id bigint,organisation_unit_id bigint,status text,effective_from date,effective_to date);
 CREATE TEMP TABLE scheme(id bigint,name text,scheme_code text,organisation_unit_id bigint,is_current boolean,affiliation text,level_of_care text);
 CREATE TEMP TABLE policy(id bigint,scheme_id bigint,is_current boolean);
 CREATE TEMP TABLE policy_premium(id bigint,payment_frequency text);
 CREATE TEMP TABLE policy_member(id bigint,policy_id bigint,member_id bigint,principal_policy_member_id bigint,is_current boolean,effective_date date,expiry_date date,status text DEFAULT 'active',is_principal boolean DEFAULT TRUE);
 CREATE TEMP TABLE member(id bigint,number text,date_of_birth date,gender text,is_current boolean);
 CREATE TEMP TABLE premium_invoice(id bigint,policy_id bigint,principal_policy_member_id bigint,policy_premium_id bigint,billing_period_start date,billing_period_end date,invoice_date date,due_date date,total_amount_payable numeric,status text);
 CREATE TEMP TABLE premium_payment(id bigint,premium_invoice_id bigint,payment_amount numeric,payment_status text,payment_date timestamp,payment_method text);
 CREATE TEMP TABLE "group"(id bigint,group_name text,is_current boolean);
 CREATE TEMP TABLE group_member(member_id bigint,group_id bigint,is_current boolean,join_date date,exit_date date,
 id bigserial, created_at timestamp DEFAULT '2020-01-01', updated_by text, member_role text DEFAULT 'member', membership_number text);
 CREATE TEMP TABLE access_audit_log(table_name text,record_id bigint,operation text,occurred_at timestamptz,before jsonb,after jsonb);
 INSERT INTO organisation_unit_hierrachy VALUES(1,NULL,1,'Country','ACTIVE',TRUE,NULL,NULL,NULL),(2,1,6,'Facility','ACTIVE',TRUE,'III','PNFP','UCMB'),(3,1,6,'Other','ACTIVE',TRUE,NULL,NULL,NULL);
 INSERT INTO user_organization VALUES(10,2,'ACTIVE','2020-01-01',NULL),(10,2,'ACTIVE','2020-01-01',NULL),(11,3,'ACTIVE','2020-01-01',NULL);
 INSERT INTO scheme VALUES(1,'Scheme','SCH',2,TRUE,'UPMB','Hospital'),(2,'Other','OTHER',3,TRUE,NULL,NULL);
 INSERT INTO policy VALUES(1,1,TRUE),(2,2,TRUE);
 INSERT INTO policy_premium VALUES(1,'QUARTERLY');
 INSERT INTO member VALUES(1,'M1','2000-01-01','male',TRUE),(2,'M2','2001-01-01','female',TRUE),(3,'M3','2000-01-01','male',TRUE);
 INSERT INTO policy_member VALUES(1,1,1,NULL,TRUE,'2026-01-01','2026-12-31'),(2,1,2,1,TRUE,'2026-01-01','2026-12-31'),(3,2,3,NULL,TRUE,'2026-01-01','2026-12-31');
 INSERT INTO premium_invoice VALUES
 (1,1,1,1,'2026-01-01','2026-03-31','2026-02-01','2026-02-05',300,'PAID'),
 (2,1,1,1,'2026-01-01','2026-03-31','2026-02-01','2026-02-05',100,'PARTIALLY_PAID'),
 (3,1,1,1,'2026-01-01','2026-03-31','2026-02-01','2026-02-05',100,'UNPAID'),
 (4,1,1,1,'2026-01-01','2026-03-31','2026-02-01','2026-03-05',100,'UNPAID'),
 (5,1,1,1,'2026-01-01','2026-03-31','2026-02-01','2026-02-05',0,'PAID'),
 (6,2,3,1,'2026-01-01','2026-03-31','2026-02-01','2026-02-05',900,'PAID'),
 (7,1,1,1,'2026-01-01','2026-03-31','2026-02-01','2026-02-05',100,'CANCELLED');
 INSERT INTO premium_payment VALUES(1,1,100,'COMPLETED','2026-02-02','CASH'),(2,1,200,'COMPLETED','2026-02-03','MOBILE_MONEY'),(3,2,40,'COMPLETED','2026-02-04','CARD'),(4,2,60,'COMPLETED','2026-03-01','CASH'),(5,3,100,'FAILED','2026-02-01','CASH'),(6,6,900,'COMPLETED','2026-02-01','CASH'),(7,7,100,'COMPLETED','2026-02-01','CASH');`)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := reports.PremiumPayments(ctx, tx, 10, "2026-02-01", "2026-02-28")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Level     string   `json:"facility_type"`
		Bureau    string   `json:"bureau"`
		InvoiceID int64    `json:"invoice_id"`
		MemberID  int64    `json:"member_id"`
		Amount    float64  `json:"premium_paid"`
		Balance   *float64 `json:"balance"`
		Size      int      `json:"household_size"`
		Status    string   `json:"payment_status"`
	}
	if err = json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 12 {
		t.Fatalf("got %d rows: %s", len(rows), raw)
	}
	total := 0.0
	statuses := map[int64]string{1: "Paid", 2: "Partial", 3: "Overdue", 4: "Unpaid", 5: "Waived/free"}
	for _, row := range rows {
		if row.Level != "Hospital" {
			t.Fatalf("expected scheme level Hospital, got %q", row.Level)
		}
		if row.Bureau != "UPMB" {
			t.Fatalf("expected scheme affiliation UPMB, got %q", row.Bureau)
		}
		if row.MemberID == 3 || row.InvoiceID > 5 {
			t.Fatal("scope/cancelled invoice leak")
		}
		if row.Size != 2 || row.Status != statuses[row.InvoiceID] {
			t.Fatalf("unexpected row: %+v", row)
		}
		if row.Status == "Partial" {
			if row.Balance == nil || *row.Balance != 30 {
				t.Fatalf("partial invoice should have a balance of 30 per client: %+v", row)
			}
		} else if row.Balance != nil {
			t.Fatalf("unexpected balance for status %s: %v", row.Status, *row.Balance)
		}
		total += row.Amount
	}
	if total != 340 {
		t.Fatalf("payment allocations total %v, want 340", total)
	}
	raw, err = reports.PremiumPayments(ctx, tx, 99, "2026-02-01", "2026-02-28")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "[]" {
		t.Fatalf("unassigned user received records: %s", raw)
	}
}
