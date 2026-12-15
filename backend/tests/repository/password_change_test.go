package repository_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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
