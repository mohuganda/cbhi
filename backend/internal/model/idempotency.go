package model

import (
	"net/http"
	"time"
)

const (
	IdempotencyStatusInProgress = "IN_PROGRESS"
	IdempotencyStatusCompleted  = "COMPLETED"
)

// IdempotencyRequest identifies a request made with an Idempotency-Key header.
// Keys are scoped to the authenticated user, so two users may use the same key.
type IdempotencyRequest struct {
	UserID      int64
	Key         string
	Method      string
	Path        string
	Fingerprint string
	LockToken   string
	LockedUntil time.Time
	ExpiresAt   time.Time
}

// StoredResponse is the response captured from the first execution of a request.
type StoredResponse struct {
	Status  int
	Headers http.Header
	Body    []byte
}

// IdempotencyRecord is the stored state of an idempotency key.
type IdempotencyRecord struct {
	Method      string
	Path        string
	Fingerprint string
	Status      string
	LockedUntil time.Time
	ExpiresAt   time.Time
	Response    *StoredResponse
}

type IdempotencyOutcome int

const (
	// IdempotencyExecute means the caller holds the lock and must run the request.
	IdempotencyExecute IdempotencyOutcome = iota
	// IdempotencyReplay means the request already completed; replay its response.
	IdempotencyReplay
	// IdempotencyInProgress means another request with the key is still running.
	IdempotencyInProgress
	// IdempotencyMismatch means the key was used for a different request.
	IdempotencyMismatch
)

// DecideIdempotency decides what to do with a request whose key already has a
// stored record. A nil record means the key is unused.
//
//   - An expired record no longer binds the key, so the request runs as new.
//   - A key reused for a different method, path or body is rejected, even while
//     the first request is still running, so a key never covers two requests.
//   - A completed record is replayed.
//   - A running request blocks retries until its lock lapses. A lapsed lock means
//     the first attempt crashed before finishing, so the retry takes over.
func DecideIdempotency(existing *IdempotencyRecord, req IdempotencyRequest, now time.Time) IdempotencyOutcome {
	if existing == nil || !existing.ExpiresAt.After(now) {
		return IdempotencyExecute
	}
	if existing.Method != req.Method || existing.Path != req.Path || existing.Fingerprint != req.Fingerprint {
		return IdempotencyMismatch
	}
	if existing.Status == IdempotencyStatusCompleted && existing.Response != nil {
		return IdempotencyReplay
	}
	if existing.LockedUntil.After(now) {
		return IdempotencyInProgress
	}
	return IdempotencyExecute
}

// ShouldStoreIdempotentResponse reports whether a response is final and may be
// replayed. Server errors and responses that may change on retry (expired
// access, timeouts, rate limits) release the key so the client can try again.
func ShouldStoreIdempotentResponse(status int) bool {
	switch {
	case status >= 500:
		return false
	case status == http.StatusUnauthorized, status == http.StatusForbidden,
		status == http.StatusRequestTimeout, status == http.StatusTooEarly,
		status == http.StatusTooManyRequests:
		return false
	}
	return true
}
