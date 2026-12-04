package model_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

func TestDecideIdempotency(t *testing.T) {
	now := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	req := model.IdempotencyRequest{Method: "POST", Path: "/members", Fingerprint: "abc"}
	record := func(change func(*model.IdempotencyRecord)) *model.IdempotencyRecord {
		r := &model.IdempotencyRecord{Method: "POST", Path: "/members", Fingerprint: "abc",
			Status: model.IdempotencyStatusInProgress, LockedUntil: now.Add(time.Minute), ExpiresAt: now.Add(time.Hour)}
		change(r)
		return r
	}
	completed := func(r *model.IdempotencyRecord) {
		r.Status = model.IdempotencyStatusCompleted
		r.LockedUntil = time.Time{}
		r.Response = &model.StoredResponse{Status: 201}
	}
	for _, tc := range []struct {
		name     string
		existing *model.IdempotencyRecord
		want     model.IdempotencyOutcome
	}{
		{"unused key", nil, model.IdempotencyExecute},
		{"completed", record(completed), model.IdempotencyReplay},
		{"running", record(func(*model.IdempotencyRecord) {}), model.IdempotencyInProgress},
		{"lock lapsed", record(func(r *model.IdempotencyRecord) { r.LockedUntil = now }), model.IdempotencyExecute},
		{"expired", record(func(r *model.IdempotencyRecord) { completed(r); r.ExpiresAt = now }), model.IdempotencyExecute},
		{"expired different request", record(func(r *model.IdempotencyRecord) { completed(r); r.ExpiresAt = now; r.Fingerprint = "x" }), model.IdempotencyExecute},
		{"different body", record(func(r *model.IdempotencyRecord) { completed(r); r.Fingerprint = "x" }), model.IdempotencyMismatch},
		{"different path", record(func(r *model.IdempotencyRecord) { r.Path = "/groups" }), model.IdempotencyMismatch},
		{"different method", record(func(r *model.IdempotencyRecord) { r.Method = "PUT" }), model.IdempotencyMismatch},
		{"lapsed lock different request", record(func(r *model.IdempotencyRecord) { r.LockedUntil = now; r.Fingerprint = "x" }), model.IdempotencyMismatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := model.DecideIdempotency(tc.existing, req, now); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShouldStoreIdempotentResponse(t *testing.T) {
	for status, want := range map[int]bool{
		http.StatusOK: true, http.StatusCreated: true, http.StatusNoContent: true,
		http.StatusBadRequest: true, http.StatusNotFound: true, http.StatusConflict: true, http.StatusUnprocessableEntity: true,
		http.StatusUnauthorized: false, http.StatusForbidden: false, http.StatusRequestTimeout: false,
		http.StatusTooEarly: false, http.StatusTooManyRequests: false,
		http.StatusInternalServerError: false, http.StatusBadGateway: false, http.StatusServiceUnavailable: false,
	} {
		if got := model.ShouldStoreIdempotentResponse(status); got != want {
			t.Errorf("status %d: got %v, want %v", status, got, want)
		}
	}
}
