package repository_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// The auth service finds ChangePassword by type assertion; keep it on the repository it is given.
var _ interface {
	ChangePassword(context.Context, int64, string, string, string) error
} = (*repository.AuthRepository)(nil)

func TestPasswordChangeClearsRequirement(t *testing.T) {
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
	var userID int64
	if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,is_active,must_change_password,created_by)
		VALUES('new-user','old','new-user@example.com','active',TRUE,TRUE,'test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	auth := repository.NewAuthRepository(tx)
	session, _, err := auth.CreateSession(ctx, userID, time.Now().Add(time.Hour), "", time.Minute, false)
	if err != nil {
		t.Fatal(err)
	}
	if ended, mustChange, err := auth.SessionStatus(ctx, userID, session); err != nil || ended != "" || !mustChange {
		t.Fatalf("new account: ended=%q mustChange=%v err=%v", ended, mustChange, err)
	}
	if err := auth.ChangePassword(ctx, userID, "stale", "new", "new-user"); err == nil {
		t.Fatal("changed the password from a stale hash")
	}
	if err := auth.ChangePassword(ctx, userID, "old", "new", "new-user"); err != nil {
		t.Fatal(err)
	}
	if ended, mustChange, err := auth.SessionStatus(ctx, userID, session); err != nil || ended != "" || mustChange {
		t.Fatalf("after change: ended=%q mustChange=%v err=%v", ended, mustChange, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE "user" SET status='inactive', must_change_password=TRUE WHERE id=$1`, userID); err != nil {
		t.Fatal(err)
	}
	if ended, _, err := auth.SessionStatus(ctx, userID, session); err != nil || ended != "account_inactive" {
		t.Fatalf("inactive account: ended=%q err=%v", ended, err)
	}
}

func TestAdminPasswordReset(t *testing.T) {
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
	// Facilities are the lowest level, so neither unit contains the other.
	var mine, other int64
	if err := tx.QueryRow(ctx, `SELECT MIN(id), MAX(id) FROM organisation_unit_hierrachy WHERE hierarchy_level = 6 AND is_current AND status = 'ACTIVE'`).Scan(&mine, &other); err != nil || mine == other {
		t.Fatalf("need two facilities: %v", err)
	}
	ids := map[string]int64{}
	uuids := map[string]pgtype.UUID{}
	for _, row := range []struct {
		name, status string
		unit         int64
	}{{"reset-admin", "active", mine}, {"reset-target", "active", mine}, {"reset-inactive", "inactive", mine}, {"reset-outsider", "active", other}} {
		var id int64
		var uuid pgtype.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO "user"(username,password_hash,email,status,is_active,created_by) VALUES($1::text,'old',$1::text||'@example.com',$2,TRUE,'test') RETURNING id, uuid`, row.name, row.status).Scan(&id, &uuid); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_organization(user_id,organisation_unit_id,created_by) VALUES($1,$2,'test')`, id, row.unit); err != nil {
			t.Fatal(err)
		}
		ids[row.name], uuids[row.name] = id, uuid
	}
	auth := repository.NewAuthRepository(tx)
	var sessions []string
	for range 2 {
		// Replacing keeps one open session; the second sign-in ends the first, so one is open at reset.
		session, _, err := auth.CreateSession(ctx, ids["reset-target"], time.Now().Add(time.Hour), "", time.Minute, true)
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, session)
	}
	users := repository.NewUserRepository(tx)
	ended, err := users.ResetPassword(ctx, ids["reset-admin"], uuids["reset-target"], "new-hash", "reset-admin")
	if err != nil || ended != 1 {
		t.Fatalf("reset: ended=%d err=%v", ended, err)
	}
	var hash string
	var mustChange bool
	if err := tx.QueryRow(ctx, `SELECT password_hash, must_change_password FROM "user" WHERE id = $1`, ids["reset-target"]).Scan(&hash, &mustChange); err != nil || hash != "new-hash" || !mustChange {
		t.Fatalf("after reset: hash=%q mustChange=%v err=%v", hash, mustChange, err)
	}
	if status, _, err := auth.SessionStatus(ctx, ids["reset-target"], sessions[1]); err != nil || status != "password_reset" {
		t.Fatalf("the open session should end as password_reset: %q %v", status, err)
	}
	for _, tc := range []struct {
		name   string
		target string
		want   error
	}{
		{"user outside the admin's units", "reset-outsider", repository.ErrUserNotFound},
		{"inactive user", "reset-inactive", repository.ErrUserInactive},
		{"the admin's own account", "reset-admin", repository.ErrOwnPassword},
	} {
		if _, err := users.ResetPassword(ctx, ids["reset-admin"], uuids[tc.target], "x", "reset-admin"); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if err := tx.QueryRow(ctx, `SELECT password_hash FROM "user" WHERE id = $1`, ids["reset-outsider"]).Scan(&hash); err != nil || hash != "old" {
		t.Fatalf("a refused reset must not change the password: %q %v", hash, err)
	}
}
