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
	// Minimal group and member fixtures; group_member keeps the real columns.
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
		{"current member by id, already in the group", "GRP-T", 1, "", repository.ErrAlreadyInGroup},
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
			day := map[string]int{"current member by number": 1}[tc.name] + 10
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

func TestOneCurrentGroupPerMember(t *testing.T) {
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
	// group_member copies the real table, including the one-current-membership index.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE "group"(id bigint, group_number text, status text DEFAULT 'active', is_current boolean DEFAULT TRUE);
 CREATE TEMP TABLE member(id bigint, number text, is_current boolean DEFAULT TRUE, status text DEFAULT 'active', deceased boolean DEFAULT FALSE);
 CREATE TEMP TABLE group_member (LIKE public.group_member INCLUDING ALL);
 INSERT INTO "group"(id,group_number) VALUES(1,'GRP-A'),(2,'GRP-B');
 INSERT INTO "group"(id,group_number,status) VALUES(3,'GRP-OFF','inactive');
 INSERT INTO member(id,number) VALUES(1,'MEM-1');`); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewGroupMemberRepository(tx)
	assign := func(group string, day time.Time) error {
		_, err := repo.Assign(ctx, &model.GroupMemberAssignment{GroupNumber: group, MemberID: 1, GroupMember: model.GroupMember{JoinDate: day, IsCurrent: true, CreatedBy: "test"}})
		return err
	}
	current := func() (groups []int64, ended int) {
		rows, err := tx.Query(ctx, `SELECT group_id FROM group_member WHERE member_id=1 AND is_current ORDER BY group_id`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id int64
			_ = rows.Scan(&id)
			groups = append(groups, id)
		}
		rows.Close()
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM group_member WHERE member_id=1 AND NOT is_current AND exit_date IS NOT NULL`).Scan(&ended)
		return groups, ended
	}
	jan, jun := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if err := assign("GRP-A", jan); err != nil {
		t.Fatal(err)
	}
	if err := assign("GRP-A", jun); !errors.Is(err, repository.ErrAlreadyInGroup) {
		t.Fatalf("same group again: %v", err)
	}
	// Assigning another group ends the current membership on the new join date.
	if err := assign("GRP-B", jun); err != nil {
		t.Fatal(err)
	}
	var exit string
	if err := tx.QueryRow(ctx, `SELECT exit_date::text FROM group_member WHERE member_id=1 AND group_id=1`).Scan(&exit); err != nil || exit != "2026-06-01" {
		t.Fatalf("ended membership exit date %q (%v)", exit, err)
	}
	if groups, ended := current(); len(groups) != 1 || groups[0] != 2 || ended != 1 {
		t.Fatalf("after assign: current %v, ended %d", groups, ended)
	}
	// The member update path: same group is a no-op, another group moves, empty ends it.
	if err := repo.MoveToGroup(ctx, 1, "GRP-B", "test"); err != nil {
		t.Fatal(err)
	}
	if groups, ended := current(); len(groups) != 1 || groups[0] != 2 || ended != 1 {
		t.Fatalf("no-op move changed memberships: %v %d", groups, ended)
	}
	if err := repo.MoveToGroup(ctx, 1, "GRP-A", "test"); err != nil {
		t.Fatal(err)
	}
	if groups, ended := current(); len(groups) != 1 || groups[0] != 1 || ended != 2 {
		t.Fatalf("after move: current %v, ended %d", groups, ended)
	}
	for group, want := range map[string]error{"GRP-OFF": repository.ErrGroupInactive, "GRP-MISSING": repository.ErrGroupNotFound} {
		if err := repo.MoveToGroup(ctx, 1, group, "test"); !errors.Is(err, want) {
			t.Fatalf("move to %s: %v", group, err)
		}
	}
	if err := repo.MoveToGroup(ctx, 1, "", "test"); err != nil {
		t.Fatal(err)
	}
	if groups, _ := current(); len(groups) != 0 {
		t.Fatalf("clearing the group left %v", groups)
	}
	// The database refuses a second current membership written directly.
	if _, err := tx.Exec(ctx, `INSERT INTO group_member(group_id,member_id,join_date,is_current,created_by) VALUES(1,1,'2026-07-01',TRUE,'test'),(2,1,'2026-07-02',TRUE,'test')`); err == nil {
		t.Fatal("two current memberships were accepted")
	}
}
