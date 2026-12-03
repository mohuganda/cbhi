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
	// Assign reads only id, number, status, deceased and is_current from group
	// and member, so those fixtures stay minimal; group_member keeps the real
	// columns and keys.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE "group"(id bigint, group_number text, status text DEFAULT 'active', is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE member(id bigint, number text UNIQUE, is_current boolean, status text DEFAULT 'active', deceased boolean DEFAULT FALSE);
 CREATE TEMP TABLE group_member (LIKE public.group_member INCLUDING ALL);
 INSERT INTO "group"(id,group_number,status) VALUES(1,'GRP-T','ACTIVE'),(2,'GRP-INACTIVE','inactive');
 INSERT INTO member(id,number,is_current) VALUES(1,'MEM-CURRENT',TRUE),(2,'MEM-DELETED',FALSE);
 INSERT INTO member(id,number,is_current,status,deceased) VALUES(3,'MEM-INACTIVE',TRUE,'inactive',FALSE),(4,'MEM-DECEASED',TRUE,'inactive',TRUE),(5,'MEM-PENDING',TRUE,'pending',FALSE);`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewGroupMemberRepository(tx)
	assign := func(group string, memberID int64, number string, day int) error {
		_, err := repo.Assign(ctx, &model.GroupMemberAssignment{
			GroupNumber: group, MemberID: memberID, MemberNumber: number,
			GroupMember: model.GroupMember{JoinDate: time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC), IsCurrent: true, CreatedBy: "test"},
		})
		return err
	}
	for _, tc := range []struct {
		name     string
		group    string
		memberID int64
		number   string
		wantErr  error
	}{
		{"current member by number", "GRP-T", 0, "MEM-CURRENT", nil},
		{"current member by id", "GRP-T", 1, "", nil},
		{"soft-deleted member by number", "GRP-T", 0, "MEM-DELETED", repository.ErrGroupMemberNotFound},
		{"soft-deleted member by id", "GRP-T", 2, "", repository.ErrGroupMemberNotFound},
		{"unknown number", "GRP-T", 0, "MEM-MISSING", repository.ErrGroupMemberNotFound},
		{"inactive group", "GRP-INACTIVE", 1, "", repository.ErrGroupInactive},
		{"unknown group", "GRP-MISSING", 1, "", repository.ErrGroupNotFound},
		{"inactive member", "GRP-T", 3, "", repository.ErrGroupMemberInactive},
		{"deceased member", "GRP-T", 4, "", repository.ErrGroupMemberDeceased},
		{"pending member", "GRP-T", 5, "", repository.ErrGroupMemberInactive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Each case uses its own join date to avoid the unique (group, member, join_date) key.
			day := map[string]int{"current member by number": 1, "current member by id": 2}[tc.name] + 10
			err := assign(tc.group, tc.memberID, tc.number, day)
			if tc.wantErr == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestGroupMemberAssignRejectionsWriteNothing(t *testing.T) {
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
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE "group"(id bigint, group_number text, status text, is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE member(id bigint, number text UNIQUE, is_current boolean DEFAULT TRUE, status text, deceased boolean);
 CREATE TEMP TABLE group_member (LIKE public.group_member INCLUDING ALL);
 INSERT INTO "group"(id,group_number,status) VALUES(1,'GRP-OFF','inactive'),(2,'GRP-ON','active');
 INSERT INTO member(id,number,status,deceased) VALUES(1,'MEM-OFF','inactive',FALSE),(2,'MEM-DEAD','active',TRUE);`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewGroupMemberRepository(tx)
	for _, tc := range []struct {
		group  string
		member int64
	}{{"GRP-OFF", 1}, {"GRP-ON", 1}, {"GRP-ON", 2}} {
		if _, err := repo.Assign(ctx, &model.GroupMemberAssignment{GroupNumber: tc.group, MemberID: tc.member, GroupMember: model.GroupMember{JoinDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), IsCurrent: true, CreatedBy: "test"}}); err == nil {
			t.Fatalf("assigning member %d to %s should fail", tc.member, tc.group)
		}
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM group_member`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rejected assignments wrote %d rows (%v)", count, err)
	}
}
