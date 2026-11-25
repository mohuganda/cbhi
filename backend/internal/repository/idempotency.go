package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

// ErrIdempotencyLockLost means the lock on a key was taken over by a retry
// after it lapsed, so this request may no longer record or release the key.
var ErrIdempotencyLockLost = errors.New("idempotency key lock was lost")

type IdempotencyRepository struct{ db DBTX }

func NewIdempotencyRepository(db DBTX) *IdempotencyRepository {
	return &IdempotencyRepository{db: db}
}

// Begin claims the key for req, or reports how an earlier use of it should be
// handled. The claim and the check run in one transaction, so concurrent
// requests with the same key cannot both execute.
func (r *IdempotencyRepository) Begin(ctx context.Context, req model.IdempotencyRequest, now time.Time) (model.IdempotencyOutcome, *model.StoredResponse, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return 0, nil, errors.New("begin idempotent request: database does not support transactions")
	}
	// A record can be removed by expiry cleanup between the insert and the
	// select, so a second attempt is made before giving up.
	for attempt := 0; attempt < 2; attempt++ {
		outcome, response, retry, err := r.begin(ctx, beginner, req, now)
		if err != nil || !retry {
			return outcome, response, err
		}
	}
	return 0, nil, errors.New("begin idempotent request: key changed concurrently")
}

func (r *IdempotencyRepository) begin(ctx context.Context, beginner transactionBeginner, req model.IdempotencyRequest, now time.Time) (model.IdempotencyOutcome, *model.StoredResponse, bool, error) {
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return 0, nil, false, fmt.Errorf("begin idempotency transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `INSERT INTO idempotency_key (user_id, idempotency_key,
		request_method, request_path, request_hash, status, lock_token, locked_until, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, 'IN_PROGRESS', $6, $7, $8, $9)
		ON CONFLICT (user_id, idempotency_key) DO NOTHING`,
		req.UserID, req.Key, req.Method, req.Path, req.Fingerprint, req.LockToken, req.LockedUntil, req.ExpiresAt, now)
	if err != nil {
		return 0, nil, false, fmt.Errorf("claim idempotency key: %w", err)
	}
	if tag.RowsAffected() == 1 {
		if err := tx.Commit(ctx); err != nil {
			return 0, nil, false, fmt.Errorf("commit idempotency claim: %w", err)
		}
		return model.IdempotencyExecute, nil, false, nil
	}

	var existing model.IdempotencyRecord
	var lockedUntil *time.Time
	var responseStatus *int
	var responseHeaders []byte
	var responseBody []byte
	err = tx.QueryRow(ctx, `SELECT request_method, request_path, request_hash, status,
		locked_until, expires_at, response_status, response_headers, response_body
		FROM idempotency_key WHERE user_id = $1 AND idempotency_key = $2 FOR UPDATE`,
		req.UserID, req.Key).Scan(&existing.Method, &existing.Path, &existing.Fingerprint,
		&existing.Status, &lockedUntil, &existing.ExpiresAt, &responseStatus, &responseHeaders, &responseBody)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, true, nil
	}
	if err != nil {
		return 0, nil, false, fmt.Errorf("load idempotency key: %w", err)
	}
	if lockedUntil != nil {
		existing.LockedUntil = *lockedUntil
	}
	if responseStatus != nil {
		existing.Response = &model.StoredResponse{Status: *responseStatus, Body: responseBody, Headers: http.Header{}}
		if len(responseHeaders) > 0 {
			if err := json.Unmarshal(responseHeaders, &existing.Response.Headers); err != nil {
				return 0, nil, false, fmt.Errorf("decode stored response headers: %w", err)
			}
		}
	}

	outcome := model.DecideIdempotency(&existing, req, now)
	if outcome != model.IdempotencyExecute {
		return outcome, existing.Response, false, nil
	}
	// The record expired, or its first attempt never finished: claim it afresh.
	if _, err := tx.Exec(ctx, `UPDATE idempotency_key SET request_method = $3, request_path = $4,
		request_hash = $5, status = 'IN_PROGRESS', lock_token = $6, locked_until = $7, expires_at = $8,
		response_status = NULL, response_headers = NULL, response_body = NULL,
		created_at = $9, completed_at = NULL
		WHERE user_id = $1 AND idempotency_key = $2`,
		req.UserID, req.Key, req.Method, req.Path, req.Fingerprint, req.LockToken, req.LockedUntil, req.ExpiresAt, now); err != nil {
		return 0, nil, false, fmt.Errorf("reclaim idempotency key: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, nil, false, fmt.Errorf("commit idempotency reclaim: %w", err)
	}
	return model.IdempotencyExecute, nil, false, nil
}

// Complete stores the final response for replay. It only succeeds while the
// caller still holds the lock identified by lockToken.
func (r *IdempotencyRepository) Complete(ctx context.Context, userID int64, key, lockToken string, response model.StoredResponse, now time.Time) error {
	headers, err := json.Marshal(response.Headers)
	if err != nil {
		return fmt.Errorf("encode response headers: %w", err)
	}
	body := response.Body
	if body == nil {
		body = []byte{}
	}
	tag, err := r.db.Exec(ctx, `UPDATE idempotency_key SET status = 'COMPLETED',
		response_status = $4, response_headers = $5, response_body = $6,
		locked_until = NULL, completed_at = $7
		WHERE user_id = $1 AND idempotency_key = $2 AND lock_token = $3 AND status = 'IN_PROGRESS'`,
		userID, key, lockToken, response.Status, headers, body, now)
	if err != nil {
		return fmt.Errorf("store idempotent response: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrIdempotencyLockLost
	}
	return nil
}

// Release frees a key whose request failed in a way the client may retry.
func (r *IdempotencyRepository) Release(ctx context.Context, userID int64, key, lockToken string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM idempotency_key
		WHERE user_id = $1 AND idempotency_key = $2 AND lock_token = $3 AND status = 'IN_PROGRESS'`,
		userID, key, lockToken)
	if err != nil {
		return fmt.Errorf("release idempotency key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrIdempotencyLockLost
	}
	return nil
}

// DeleteExpired removes records whose retention period has ended.
func (r *IdempotencyRepository) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM idempotency_key WHERE expires_at <= $1`, now)
	if err != nil {
		return 0, fmt.Errorf("delete expired idempotency keys: %w", err)
	}
	return tag.RowsAffected(), nil
}
