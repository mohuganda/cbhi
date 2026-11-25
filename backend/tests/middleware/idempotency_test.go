package middleware_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

// memoryStore mirrors the database store: one record per user and key, claimed
// atomically, with completion and release guarded by the lock token.
type memoryStore struct {
	mu       sync.Mutex
	records  map[string]*memoryRecord
	beginErr error
}

type memoryRecord struct {
	model.IdempotencyRecord
	lockToken string
}

func newMemoryStore() *memoryStore { return &memoryStore{records: map[string]*memoryRecord{}} }

func storeKey(userID int64, key string) string {
	return fmt.Sprintf("%d\x00%s", userID, key)
}

func (s *memoryStore) Begin(_ context.Context, req model.IdempotencyRequest, now time.Time) (model.IdempotencyOutcome, *model.StoredResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.beginErr != nil {
		return 0, nil, s.beginErr
	}
	k := storeKey(req.UserID, req.Key)
	var existing *model.IdempotencyRecord
	if record, ok := s.records[k]; ok {
		existing = &record.IdempotencyRecord
	}
	outcome := model.DecideIdempotency(existing, req, now)
	if outcome == model.IdempotencyExecute {
		s.records[k] = &memoryRecord{lockToken: req.LockToken, IdempotencyRecord: model.IdempotencyRecord{
			Method: req.Method, Path: req.Path, Fingerprint: req.Fingerprint, Status: model.IdempotencyStatusInProgress,
			LockedUntil: req.LockedUntil, ExpiresAt: req.ExpiresAt,
		}}
		return outcome, nil, nil
	}
	return outcome, existing.Response, nil
}

func (s *memoryStore) Complete(_ context.Context, userID int64, key, lockToken string, response model.StoredResponse, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.records[storeKey(userID, key)]
	if !ok || record.lockToken != lockToken || record.Status != model.IdempotencyStatusInProgress {
		return errors.New("lock lost")
	}
	record.Status = model.IdempotencyStatusCompleted
	record.Response = &response
	return nil
}

func (s *memoryStore) Release(_ context.Context, userID int64, key, lockToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := storeKey(userID, key)
	record, ok := s.records[k]
	if !ok || record.lockToken != lockToken || record.Status != model.IdempotencyStatusInProgress {
		return errors.New("lock lost")
	}
	delete(s.records, k)
	return nil
}

func (s *memoryStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.records)
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type fixture struct {
	t       *testing.T
	store   *memoryStore
	clock   *clock
	tokens  *service.TokenManager
	handler http.Handler
	calls   atomic.Int64
}

// newFixture builds Authenticate -> Idempotency -> next, counting calls to next.
func newFixture(t *testing.T, next func(w http.ResponseWriter, r *http.Request)) *fixture {
	t.Helper()
	f := &fixture{t: t, store: newMemoryStore(), clock: &clock{now: time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)},
		tokens: service.NewTokenManager("01234567890123456789012345678901", time.Hour)}
	idempotent := middleware.Idempotency(f.store, middleware.IdempotencyOptions{TTL: time.Hour, Lease: time.Minute, MaxBody: 64, Now: f.clock.Now})
	f.handler = middleware.Authenticate(f.tokens)(idempotent(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		next(w, r)
	})))
	return f
}

func (f *fixture) do(userID int64, method, path, body string, keys ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	token, err := f.tokens.Issue(model.Principal{UserID: userID, UserUUID: "uuid", Username: "user"})
	if err != nil {
		f.t.Fatal(err)
	}
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	for _, key := range keys {
		request.Header.Add(middleware.IdempotencyKeyHeader, key)
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

// echoCreated responds 201 with the request body, so replays can be compared.
func echoCreated(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Location", "/api/v1/things/1")
	w.Header().Set("X-Request-Specific", "not-replayed")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write(body)
}

func TestIdempotencyReplaysCompletedRequest(t *testing.T) {
	t.Parallel()
	f := newFixture(t, echoCreated)
	first := f.do(1, http.MethodPost, "/things", `{"a":1}`, "key-1")
	second := f.do(1, http.MethodPost, "/things", `{"a":1}`, "key-1")
	if f.calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", f.calls.Load())
	}
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("statuses %d and %d, want 201", first.Code, second.Code)
	}
	if first.Body.String() != `{"a":1}` || second.Body.String() != first.Body.String() {
		t.Fatalf("replayed body %q, want %q", second.Body.String(), first.Body.String())
	}
	if second.Header().Get("Content-Type") != "application/json" || second.Header().Get("Location") != "/api/v1/things/1" {
		t.Fatalf("replayed headers missing: %v", second.Header())
	}
	if second.Header().Get("X-Request-Specific") != "" {
		t.Fatal("per-request header should not be replayed")
	}
	if first.Header().Get(middleware.IdempotentReplayedHeader) != "" || second.Header().Get(middleware.IdempotentReplayedHeader) != "true" {
		t.Fatal("only the replay should carry Idempotent-Replayed")
	}
}

func TestIdempotencyTreatsEquivalentJSONAsSameRequest(t *testing.T) {
	t.Parallel()
	f := newFixture(t, echoCreated)
	f.do(1, http.MethodPost, "/things", `{"a":1,"b":[1,2]}`, "key")
	response := f.do(1, http.MethodPost, "/things", " {\n \"b\": [1, 2], \"a\": 1 } ", "key")
	if response.Code != http.StatusCreated || f.calls.Load() != 1 {
		t.Fatalf("got %d after %d calls, want replay", response.Code, f.calls.Load())
	}
}

func TestIdempotencyKeepsLargeNumbersDistinct(t *testing.T) {
	t.Parallel()
	f := newFixture(t, echoCreated)
	f.do(1, http.MethodPost, "/things", `{"amount":10000000000000001}`, "key")
	response := f.do(1, http.MethodPost, "/things", `{"amount":10000000000000000}`, "key")
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d, want 422: amounts differing beyond float precision are different requests", response.Code)
	}
}

func TestIdempotencyRejectsKeyReuseForDifferentRequest(t *testing.T) {
	t.Parallel()
	for name, retry := range map[string]struct{ method, path, body string }{
		"different body":   {http.MethodPost, "/things", `{"a":2}`},
		"different path":   {http.MethodPost, "/others", `{"a":1}`},
		"different query":  {http.MethodPost, "/things?x=1", `{"a":1}`},
		"different method": {http.MethodPut, "/things", `{"a":1}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, echoCreated)
			f.do(1, http.MethodPost, "/things", `{"a":1}`, "key")
			response := f.do(1, retry.method, retry.path, retry.body, "key")
			if response.Code != http.StatusUnprocessableEntity || f.calls.Load() != 1 {
				t.Fatalf("got %d after %d calls, want 422 without running", response.Code, f.calls.Load())
			}
		})
	}
}

func TestIdempotencyScopesKeysToUser(t *testing.T) {
	t.Parallel()
	f := newFixture(t, echoCreated)
	f.do(1, http.MethodPost, "/things", `{"a":1}`, "shared")
	response := f.do(2, http.MethodPost, "/things", `{"a":1}`, "shared")
	if response.Header().Get(middleware.IdempotentReplayedHeader) != "" || f.calls.Load() != 2 {
		t.Fatal("another user's key must not replay this user's response")
	}
}

func TestIdempotencyRejectsConcurrentDuplicate(t *testing.T) {
	t.Parallel()
	started, release := make(chan struct{}), make(chan struct{})
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		echoCreated(w, r)
	})
	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- f.do(1, http.MethodPost, "/things", `{"a":1}`, "key") }()
	<-started
	duplicate := f.do(1, http.MethodPost, "/things", `{"a":1}`, "key")
	if duplicate.Code != http.StatusConflict || duplicate.Header().Get("Retry-After") == "" {
		t.Fatalf("got %d, want 409 with Retry-After while the first request runs", duplicate.Code)
	}
	close(release)
	if first := <-done; first.Code != http.StatusCreated {
		t.Fatalf("first request got %d", first.Code)
	}
	if replay := f.do(1, http.MethodPost, "/things", `{"a":1}`, "key"); replay.Code != http.StatusCreated || f.calls.Load() != 1 {
		t.Fatal("retry after completion should replay")
	}
}

func TestIdempotencyStoresDeterministicClientErrors(t *testing.T) {
	t.Parallel()
	f := newFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid"}`)
	})
	f.do(1, http.MethodPost, "/things", `{}`, "key")
	response := f.do(1, http.MethodPost, "/things", `{}`, "key")
	if response.Code != http.StatusBadRequest || response.Body.String() != `{"error":"invalid"}` || f.calls.Load() != 1 {
		t.Fatalf("got %d %q after %d calls, want replayed 400", response.Code, response.Body.String(), f.calls.Load())
	}
}

func TestIdempotencyReleasesRetryableFailures(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusInternalServerError, http.StatusServiceUnavailable, http.StatusForbidden, http.StatusUnauthorized, http.StatusTooManyRequests} {
		f := newFixture(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		f.do(1, http.MethodPost, "/things", `{}`, "key")
		f.do(1, http.MethodPost, "/things", `{}`, "key")
		if f.calls.Load() != 2 || f.store.count() != 0 {
			t.Fatalf("status %d: handler ran %d times with %d records, want a fresh retry", status, f.calls.Load(), f.store.count())
		}
	}
}

func TestIdempotencyReleasesKeyWhenHandlerPanics(t *testing.T) {
	t.Parallel()
	var fail atomic.Bool
	fail.Store(true)
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			panic("boom")
		}
		echoCreated(w, r)
	})
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic should reach the recovery middleware")
			}
		}()
		f.do(1, http.MethodPost, "/things", `{"a":1}`, "key")
	}()
	fail.Store(false)
	if response := f.do(1, http.MethodPost, "/things", `{"a":1}`, "key"); response.Code != http.StatusCreated || f.calls.Load() != 2 {
		t.Fatalf("got %d after %d calls, want retry to run", response.Code, f.calls.Load())
	}
}

func TestIdempotencyRunsAgainAfterExpiry(t *testing.T) {
	t.Parallel()
	f := newFixture(t, echoCreated)
	f.do(1, http.MethodPost, "/things", `{"a":1}`, "key")
	f.clock.advance(time.Hour)
	response := f.do(1, http.MethodPost, "/things", `{"a":2}`, "key")
	if response.Code != http.StatusCreated || response.Body.String() != `{"a":2}` || f.calls.Load() != 2 {
		t.Fatal("an expired key should be usable for a new request")
	}
}

func TestIdempotencyTakesOverLapsedLock(t *testing.T) {
	t.Parallel()
	started, release := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	first.Store(true)
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if first.CompareAndSwap(true, false) {
			close(started)
			<-release
		}
		echoCreated(w, r)
	})
	done := make(chan struct{})
	go func() { f.do(1, http.MethodPost, "/things", `{"a":1}`, "key"); close(done) }()
	<-started
	// The first attempt is presumed crashed once its lease lapses.
	f.clock.advance(2 * time.Minute)
	if response := f.do(1, http.MethodPost, "/things", `{"a":1}`, "key"); response.Code != http.StatusCreated {
		t.Fatalf("takeover got %d, want 201", response.Code)
	}
	close(release)
	<-done
	// The stale attempt must not overwrite the takeover's stored response.
	if replay := f.do(1, http.MethodPost, "/things", `{"a":1}`, "key"); replay.Header().Get(middleware.IdempotentReplayedHeader) != "true" || f.calls.Load() != 2 {
		t.Fatal("takeover result should be replayed")
	}
}

func TestIdempotencyValidatesKey(t *testing.T) {
	t.Parallel()
	for name, keys := range map[string][]string{
		"empty":     {""},
		"too long":  {strings.Repeat("k", 256)},
		"space":     {"has space"},
		"non-ascii": {"clé"},
		"control":   {"tab\tkey"},
		"repeated":  {"one", "two"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, echoCreated)
			if response := f.do(1, http.MethodPost, "/things", `{}`, keys...); response.Code != http.StatusBadRequest || f.calls.Load() != 0 {
				t.Fatalf("got %d after %d calls, want 400", response.Code, f.calls.Load())
			}
		})
	}
	f := newFixture(t, echoCreated)
	if response := f.do(1, http.MethodPost, "/things", `{}`, strings.Repeat("k", 255)); response.Code != http.StatusCreated {
		t.Fatalf("255-character key got %d, want 201", response.Code)
	}
}

func TestIdempotencyRejectsOversizedBody(t *testing.T) {
	t.Parallel()
	f := newFixture(t, echoCreated)
	if response := f.do(1, http.MethodPost, "/things", strings.Repeat("x", 65), "key"); response.Code != http.StatusRequestEntityTooLarge || f.calls.Load() != 0 {
		t.Fatalf("got %d, want 413", response.Code)
	}
}

func TestIdempotencyFailsClosedWhenStoreUnavailable(t *testing.T) {
	t.Parallel()
	f := newFixture(t, echoCreated)
	f.store.beginErr = errors.New("database down")
	response := f.do(1, http.MethodPost, "/things", `{}`, "key")
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Retry-After") == "" || f.calls.Load() != 0 {
		t.Fatalf("got %d after %d calls, want 503 without running", response.Code, f.calls.Load())
	}
}

func TestIdempotencyPassesThroughWhenNotApplicable(t *testing.T) {
	t.Parallel()
	f := newFixture(t, echoCreated)
	f.do(1, http.MethodPost, "/things", `{}`)
	f.do(1, http.MethodPost, "/things", `{}`)
	f.do(1, http.MethodGet, "/things", ``, "key")
	f.do(1, http.MethodGet, "/things", ``, "key")
	if f.calls.Load() != 4 || f.store.count() != 0 {
		t.Fatalf("handler ran %d times with %d records, want pass-through", f.calls.Load(), f.store.count())
	}

	// Without an authenticated user there is no scope for the key.
	calls := 0
	anonymous := middleware.Idempotency(newMemoryStore(), middleware.IdempotencyOptions{})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	for range 2 {
		request := httptest.NewRequest(http.MethodPost, "/things", strings.NewReader(`{}`))
		request.Header.Set(middleware.IdempotencyKeyHeader, "key")
		anonymous.ServeHTTP(httptest.NewRecorder(), request)
	}
	if calls != 2 {
		t.Fatalf("anonymous handler ran %d times, want 2", calls)
	}
}

func TestIdempotencyStoresImplicitOK(t *testing.T) {
	t.Parallel()
	f := newFixture(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "done") })
	f.do(1, http.MethodDelete, "/things/1", ``, "key")
	response := f.do(1, http.MethodDelete, "/things/1", ``, "key")
	if response.Code != http.StatusOK || response.Body.String() != "done" || f.calls.Load() != 1 {
		t.Fatalf("got %d %q after %d calls, want replayed 200", response.Code, response.Body.String(), f.calls.Load())
	}
}
