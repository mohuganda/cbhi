package repository_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// Opt-in PostgreSQL test: all fixtures are temporary and rolled back.
func TestGroupMemberAssignIgnoresSoftDeletedMembers(t *testing.T) {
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
	// Assign reads only id, number and is_current from group and member, so
	// those fixtures stay minimal; group_member keeps the real columns and keys.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE "group"(id bigint, group_number text, is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE member(id bigint, number text UNIQUE, is_current boolean);
 CREATE TEMP TABLE group_member (LIKE public.group_member INCLUDING ALL);
 INSERT INTO "group"(id,group_number) VALUES(1,'GRP-T');
 INSERT INTO member VALUES(1,'MEM-CURRENT',TRUE),(2,'MEM-DELETED',FALSE);`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewGroupMemberRepository(tx)
	assign := func(memberID int64, number string, day int) error {
		_, err := repo.Assign(ctx, &model.GroupMemberAssignment{
			GroupNumber: "GRP-T", MemberID: memberID, MemberNumber: number,
			GroupMember: model.GroupMember{JoinDate: time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC), IsCurrent: true, CreatedBy: "test"},
		})
		return err
	}
	for _, tc := range []struct {
		name     string
		memberID int64
		number   string
		wantErr  error
	}{
		{"current member by number", 0, "MEM-CURRENT", nil},
		{"current member by id", 1, "", nil},
		{"soft-deleted member by number", 0, "MEM-DELETED", repository.ErrGroupMemberNotFound},
		{"soft-deleted member by id", 2, "", repository.ErrGroupMemberNotFound},
		{"unknown number", 0, "MEM-MISSING", repository.ErrGroupMemberNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Each case uses its own join date to avoid the unique (group, member, join_date) key.
			day := map[string]int{"current member by number": 1, "current member by id": 2}[tc.name] + 10
			err := assign(tc.memberID, tc.number, day)
			if tc.wantErr == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
