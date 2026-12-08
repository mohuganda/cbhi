package repository_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type schemePackagesDB struct {
	repository.DBTX
	tx *schemePackagesTx
}

func (db schemePackagesDB) Begin(context.Context) (pgx.Tx, error) { return db.tx, nil }

type schemePackagesTx struct {
	pgx.Tx
	failPackage           int // 1-based package whose premium insert fails; 0 for none
	policySchemeIDs       []any
	packages              int
	committed, rolledBack bool
}

type scanFunc func(dest ...any) error

func (f scanFunc) Scan(dest ...any) error { return f(dest...) }

func (tx *schemePackagesTx) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	switch {
	case strings.Contains(query, "SELECT EXISTS"):
		return scanFunc(func(dest ...any) error { *(dest[0].(*bool)) = true; return nil })
	case strings.Contains(query, "INSERT INTO scheme"):
		return scanFunc(func(dest ...any) error { *(dest[0].(*int64)) = 77; return nil })
	case strings.Contains(query, "INSERT INTO policy"):
		tx.packages++
		tx.policySchemeIDs = append(tx.policySchemeIDs, args[3])
		id := int64(500 + tx.packages)
		return scanFunc(func(dest ...any) error { *(dest[0].(*int64)) = id; return nil })
	}
	return scanFunc(func(...any) error { return errors.New("unexpected query") })
}

func (tx *schemePackagesTx) Exec(_ context.Context, query string, _ ...any) (pgconn.CommandTag, error) {
	if tx.failPackage == tx.packages && strings.Contains(query, "policy_premium") {
		return pgconn.CommandTag{}, errors.New("duplicate premium")
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}
func (tx *schemePackagesTx) Commit(context.Context) error   { tx.committed = true; return nil }
func (tx *schemePackagesTx) Rollback(context.Context) error { tx.rolledBack = true; return nil }

func schemeWithPackages() *model.Scheme {
	amount := 1000.0
	pkg := func(code string) model.Policy {
		return model.Policy{PolicyCode: code, CreatedBy: "tester", Services: []model.PolicyService{{ServiceID: 1}}, Premiums: []model.PolicyPremium{{PremiumAmount: &amount}}}
	}
	return &model.Scheme{SchemeCode: "SCH-1", Name: "Scheme", Packages: []model.Policy{pkg("A"), pkg("B")}}
}

func TestCreateSchemeWithPackagesCommitsTogether(t *testing.T) {
	tx := &schemePackagesTx{}
	created, err := repository.NewSchemeRepository(schemePackagesDB{tx: tx}).Create(context.Background(), schemeWithPackages())
	if err != nil || !tx.committed {
		t.Fatalf("scheme and packages must commit together: %v", err)
	}
	if len(created.Packages) != 2 || created.Packages[1].ID != 502 {
		t.Fatalf("created packages = %+v", created.Packages)
	}
	for _, id := range tx.policySchemeIDs {
		if id != int64(77) {
			t.Fatalf("package saved under scheme %v, want the new scheme 77", id)
		}
	}
}

func TestCreateSchemeRollsBackWhenAPackageFails(t *testing.T) {
	tx := &schemePackagesTx{failPackage: 2}
	_, err := repository.NewSchemeRepository(schemePackagesDB{tx: tx}).Create(context.Background(), schemeWithPackages())
	var packageErr *repository.PackageError
	if !errors.As(err, &packageErr) || packageErr.Index != 1 || packageErr.Code != "B" {
		t.Fatalf("error must name the failing package: %v", err)
	}
	if tx.committed || !tx.rolledBack {
		t.Fatal("a failing package must roll back the scheme too")
	}
}
