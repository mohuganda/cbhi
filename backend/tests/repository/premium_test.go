package repository_test

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"strings"
	"testing"
	"time"
)

type premiumDB struct {
	repository.DBTX
	tx *premiumTx
}

func (db premiumDB) Begin(context.Context) (pgx.Tx, error)            { return db.tx, nil }
func (db premiumDB) QueryRow(context.Context, string, ...any) pgx.Row { return policyTestRow{} }
func (db premiumDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return premiumEmptyRows{}, nil
}

type premiumEmptyRows struct{ pgx.Rows }

func (premiumEmptyRows) Next() bool { return false }
func (premiumEmptyRows) Close()     {}
func (premiumEmptyRows) Err() error { return nil }

type premiumTx struct {
	pgx.Tx
	committed  bool
	rolledBack bool
	missing    bool
	fail       string
	queries    []string
	args       [][]any
}

func (tx *premiumTx) QueryRow(_ context.Context, query string, _ ...any) pgx.Row {
	if strings.Contains(query, "FROM policy_premium") {
		return premiumRow{missing: tx.missing}
	}
	return policyTestRow{}
}
func (tx *premiumTx) Commit(context.Context) error   { tx.committed = true; return nil }
func (tx *premiumTx) Rollback(context.Context) error { tx.rolledBack = true; return nil }
func (tx *premiumTx) Exec(_ context.Context, q string, args ...any) (pgconn.CommandTag, error) {
	if !strings.Contains(q, "policy_premium") {
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	tx.queries = append(tx.queries, q)
	tx.args = append(tx.args, args)
	if tx.fail != "" && strings.Contains(q, tx.fail) {
		return pgconn.CommandTag{}, errors.New("write failed")
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

type premiumRow struct{ missing bool }

func (r premiumRow) Scan(dest ...any) error {
	if r.missing {
		return pgx.ErrNoRows
	}
	amount := 1000.0
	*(dest[0].(**float64)) = &amount
	*(dest[1].(*string)) = "ANNUALLY"
	return nil
}
func TestUpdatePolicyPremiumHistory(t *testing.T) {
	for _, tc := range []struct {
		name      string
		amount    float64
		frequency string
		missing   bool
		fail      string
		writes    int
	}{
		{"unchanged", 1000, "ANNUALLY", false, "", 0},
		{"amount changed", 2000, "ANNUALLY", false, "", 2},
		{"frequency changed", 1000, "MONTHLY", false, "", 2},
		{"no current premium", 1000, "ANNUALLY", true, "", 2},
		{"expiry failure", 2000, "ANNUALLY", false, "UPDATE", 1},
		{"insert failure", 2000, "ANNUALLY", false, "INSERT", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &premiumTx{missing: tc.missing, fail: tc.fail}
			item := &model.Policy{ID: 42, CreatedBy: "tester", Premiums: []model.PolicyPremium{{PremiumAmount: &tc.amount, PaymentFrequency: tc.frequency}}}
			before := time.Now().In(time.FixedZone("EAT", 3*60*60)).Format("2006-01-02")
			_, err := repository.NewPolicyRepository(premiumDB{tx: tx}).Update(context.Background(), item)
			after := time.Now().In(time.FixedZone("EAT", 3*60*60)).Format("2006-01-02")
			if (err != nil) != (tc.fail != "") {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.fail == "" && !tx.committed {
				t.Fatal("successful update must commit")
			}
			if tc.fail != "" && (tx.committed || !tx.rolledBack) {
				t.Fatal("failed premium update must roll back")
			}
			if len(tx.queries) != tc.writes {
				t.Fatalf("writes = %d", len(tx.queries))
			}
			if tc.writes > 0 {
				if strings.Contains(tx.queries[0], "SET premium_amount") || !strings.Contains(tx.queries[0], "LOWER(status)='active'") {
					t.Fatal("must expire only current premiums without overwriting their amounts")
				}
				date := tx.args[0][1].(string)
				if date != before && date != after {
					t.Fatal("expiry must be today's date")
				}
				if tc.writes == 2 {
					if !strings.Contains(tx.queries[1], "NULL,'ACTIVE'") || tx.args[1][3] != date || tx.args[1][0] != int64(42) {
						t.Fatal("replacement must start on expiry date with no expiry of its own")
					}
				}
			}
		})
	}
}
