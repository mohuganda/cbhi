package repository_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// idempotencyPool applies the real migration inside a throwaway schema and
// returns a pool whose connections use it, so concurrent claims are exercised
// across separate database sessions.
func idempotencyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1")
	}
	ctx := context.Background()
	migration, err := os.ReadFile("../../migrations/20261203100000_idempotency_keys.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("idempotency_test_%d", time.Now().UnixNano())
	admin, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn, err := pgx.Connect(context.Background(), os.Getenv("DATABASE_URL"))
		if err == nil {
			_, _ = conn.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
			_ = conn.Close(context.Background())
		}
	})
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	config.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `CREATE TABLE "user" (id bigint PRIMARY KEY); INSERT INTO "user" VALUES (1), (2);`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestIdempotencyRepositoryLifecycle(t *testing.T) {
	pool := idempotencyPool(t)
	ctx := context.Background()
	repo := repository.NewIdempotencyRepository(pool)
	now := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	request := func(user int64, key, token, fingerprint string, at time.Time) model.IdempotencyRequest {
		return model.IdempotencyRequest{UserID: user, Key: key, Method: "POST", Path: "/api/v1/members",
			Fingerprint: strings.Repeat(fingerprint, 64)[:64], LockToken: token,
			LockedUntil: at.Add(time.Minute), ExpiresAt: at.Add(24 * time.Hour)}
	}
	expect := func(got model.IdempotencyOutcome, err error, want model.IdempotencyOutcome) {
		t.Helper()
		if err != nil || got != want {
			t.Fatalf("got %v (%v), want %v", got, err, want)
		}
	}

	outcome, _, err := repo.Begin(ctx, request(1, "k1", "t1", "a", now), now)
	expect(outcome, err, model.IdempotencyExecute)
	outcome, _, err = repo.Begin(ctx, request(1, "k1", "t2", "a", now), now)
	expect(outcome, err, model.IdempotencyInProgress)
	outcome, _, err = repo.Begin(ctx, request(1, "k1", "t2", "b", now), now)
	expect(outcome, err, model.IdempotencyMismatch)
	outcome, _, err = repo.Begin(ctx, request(2, "k1", "t3", "a", now), now)
	expect(outcome, err, model.IdempotencyExecute)

	if err := repo.Complete(ctx, 1, "k1", "wrong-token", model.StoredResponse{Status: 201}, now); !errors.Is(err, repository.ErrIdempotencyLockLost) {
		t.Fatalf("complete with another token: got %v, want lock lost", err)
	}
	stored := model.StoredResponse{Status: 201, Headers: http.Header{"Content-Type": {"application/json"}}, Body: []byte(`{"id":7}`)}
	if err := repo.Complete(ctx, 1, "k1", "t1", stored, now); err != nil {
		t.Fatal(err)
	}
	outcome, replay, err := repo.Begin(ctx, request(1, "k1", "t4", "a", now), now)
	expect(outcome, err, model.IdempotencyReplay)
	if replay.Status != 201 || string(replay.Body) != `{"id":7}` || replay.Headers.Get("Content-Type") != "application/json" {
		t.Fatalf("unexpected replay: %+v", replay)
	}
	if err := repo.Release(ctx, 1, "k1", "t1"); !errors.Is(err, repository.ErrIdempotencyLockLost) {
		t.Fatalf("a completed key must not be released, got %v", err)
	}

	// Release frees the key for a retry.
	if err := repo.Release(ctx, 2, "k1", "t3"); err != nil {
		t.Fatal(err)
	}
	outcome, _, err = repo.Begin(ctx, request(2, "k1", "t5", "a", now), now)
	expect(outcome, err, model.IdempotencyExecute)

	// A lapsed lock is taken over, and the stale holder can no longer finish.
	later := now.Add(2 * time.Minute)
	outcome, _, err = repo.Begin(ctx, request(2, "k1", "t6", "a", later), later)
	expect(outcome, err, model.IdempotencyExecute)
	if err := repo.Complete(ctx, 2, "k1", "t5", stored, later); !errors.Is(err, repository.ErrIdempotencyLockLost) {
		t.Fatalf("stale holder completed: %v", err)
	}
	if err := repo.Complete(ctx, 2, "k1", "t6", model.StoredResponse{Status: 204, Body: nil}, later); err != nil {
		t.Fatalf("empty body should be storable: %v", err)
	}

	// An expired record is reclaimed for a different request, then cleaned up.
	expired := now.Add(25 * time.Hour)
	outcome, _, err = repo.Begin(ctx, request(1, "k1", "t7", "c", expired), expired)
	expect(outcome, err, model.IdempotencyExecute)
	removed, err := repo.DeleteExpired(ctx, expired.Add(25*time.Hour))
	if err != nil || removed != 2 {
		t.Fatalf("removed %d (%v), want 2", removed, err)
	}
}

func TestIdempotencyRepositoryConcurrentClaims(t *testing.T) {
	pool := idempotencyPool(t)
	ctx := context.Background()
	repo := repository.NewIdempotencyRepository(pool)
	now := time.Now().UTC()
	const attempts = 16
	outcomes := make(chan model.IdempotencyOutcome, attempts)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			outcome, _, err := repo.Begin(ctx, model.IdempotencyRequest{UserID: 1, Key: "race", Method: "POST",
				Path: "/api/v1/policy-members", Fingerprint: strings.Repeat("f", 64), LockToken: fmt.Sprint("token-", i),
				LockedUntil: now.Add(time.Minute), ExpiresAt: now.Add(time.Hour)}, now)
			if err != nil {
				t.Error(err)
				return
			}
			outcomes <- outcome
		}()
	}
	close(start)
	wg.Wait()
	close(outcomes)
	executed := 0
	for outcome := range outcomes {
		switch outcome {
		case model.IdempotencyExecute:
			executed++
		case model.IdempotencyInProgress:
		default:
			t.Fatalf("unexpected outcome %v", outcome)
		}
	}
	if executed != 1 {
		t.Fatalf("%d concurrent requests executed, want exactly 1", executed)
	}
}
