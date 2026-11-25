package middleware

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

const (
	IdempotencyKeyHeader      = "Idempotency-Key"
	IdempotentReplayedHeader  = "Idempotent-Replayed"
	maxIdempotencyKeyLength   = 255
	DefaultIdempotencyTTL     = 24 * time.Hour
	DefaultIdempotencyLease   = time.Minute
	DefaultIdempotencyMaxBody = 1 << 20
)

// replayedHeaders are the response headers stored and sent again on replay.
// Other headers are produced per request and are not part of the result.
var replayedHeaders = []string{"Content-Type", "Content-Disposition", "Location"}

type IdempotencyStore interface {
	Begin(ctx context.Context, req model.IdempotencyRequest, now time.Time) (model.IdempotencyOutcome, *model.StoredResponse, error)
	Complete(ctx context.Context, userID int64, key, lockToken string, response model.StoredResponse, now time.Time) error
	Release(ctx context.Context, userID int64, key, lockToken string) error
}

type IdempotencyOptions struct {
	// TTL is how long a completed response is kept for replay.
	TTL time.Duration
	// Lease is how long a running request holds the key before a retry may
	// assume it crashed and take over.
	Lease time.Duration
	// MaxBody is the largest request body accepted with an Idempotency-Key.
	MaxBody int64
	Now     func() time.Time
}

// Idempotency makes unsafe requests (POST, PUT, PATCH, DELETE) safe to retry
// when the client sends an Idempotency-Key header. The first request with a key
// runs normally and its response is stored; a retry with the same key and the
// same request receives the stored response instead of running again.
//
// It must run after authentication: keys are scoped to the authenticated user.
// Requests without the header, safe methods and anonymous requests pass through.
func Idempotency(store IdempotencyStore, options IdempotencyOptions) func(http.Handler) http.Handler {
	if options.TTL <= 0 {
		options.TTL = DefaultIdempotencyTTL
	}
	if options.Lease <= 0 {
		options.Lease = DefaultIdempotencyLease
	}
	if options.MaxBody <= 0 {
		options.MaxBody = DefaultIdempotencyMaxBody
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			values, present := r.Header[http.CanonicalHeaderKey(IdempotencyKeyHeader)]
			if !present || !unsafeMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			principal, ok := PrincipalFromContext(r.Context())
			if !ok || principal.UserID <= 0 {
				next.ServeHTTP(w, r)
				return
			}
			if len(values) != 1 {
				writeIdempotencyError(w, http.StatusBadRequest, "send exactly one Idempotency-Key header")
				return
			}
			key := values[0]
			if !validIdempotencyKey(key) {
				writeIdempotencyError(w, http.StatusBadRequest, "Idempotency-Key must be 1 to 255 visible ASCII characters")
				return
			}

			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, options.MaxBody))
			if err != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) {
					writeIdempotencyError(w, http.StatusRequestEntityTooLarge, "request body is too large")
					return
				}
				writeIdempotencyError(w, http.StatusBadRequest, "could not read request body")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))

			lockToken, err := newLockToken()
			if err != nil {
				slog.Error("generate idempotency lock token", "error", err)
				writeIdempotencyError(w, http.StatusServiceUnavailable, "request could not be processed; retry with the same Idempotency-Key")
				return
			}
			now := options.Now()
			path := r.URL.Path
			if r.URL.RawQuery != "" {
				path += "?" + r.URL.RawQuery
			}
			req := model.IdempotencyRequest{
				UserID: principal.UserID, Key: key, Method: r.Method, Path: path,
				Fingerprint: requestFingerprint(r.Method, path, r.Header.Get("Content-Type"), body),
				LockToken:   lockToken, LockedUntil: now.Add(options.Lease), ExpiresAt: now.Add(options.TTL),
			}

			outcome, stored, err := store.Begin(r.Context(), req, now)
			if err != nil {
				// Without the key record the request cannot be protected from running
				// twice, so it is refused rather than run unprotected.
				slog.Error("begin idempotent request", "error", err)
				w.Header().Set("Retry-After", "1")
				writeIdempotencyError(w, http.StatusServiceUnavailable, "request could not be processed; retry with the same Idempotency-Key")
				return
			}
			switch outcome {
			case model.IdempotencyMismatch:
				writeIdempotencyError(w, http.StatusUnprocessableEntity, "Idempotency-Key has already been used for a different request")
				return
			case model.IdempotencyInProgress:
				w.Header().Set("Retry-After", "1")
				writeIdempotencyError(w, http.StatusConflict, "a request with this Idempotency-Key is still being processed")
				return
			case model.IdempotencyReplay:
				replay(w, stored)
				return
			}

			recorder := &responseRecorder{ResponseWriter: w}
			finished := false
			defer func() {
				if finished {
					return
				}
				// The handler panicked or exited early. Free the key so the request
				// can be retried, then let the recovery middleware handle the panic.
				value := recover()
				releaseKey(store, req)
				if value != nil {
					panic(value)
				}
			}()
			next.ServeHTTP(recorder, r)
			finished = true

			status := recorder.statusCode()
			// The response may already be on its way to a client that has gone,
			// so storing it must not depend on the request context.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
			defer cancel()
			if !model.ShouldStoreIdempotentResponse(status) {
				releaseKey(store, req)
				return
			}
			response := model.StoredResponse{Status: status, Headers: http.Header{}, Body: recorder.body.Bytes()}
			for _, name := range replayedHeaders {
				if value := recorder.Header().Values(name); len(value) > 0 {
					response.Headers[name] = value
				}
			}
			if err := store.Complete(ctx, req.UserID, req.Key, req.LockToken, response, options.Now()); err != nil {
				// The request has run. Keeping the key locked makes retries wait for
				// the lease to lapse instead of running it again straight away.
				slog.Error("store idempotent response", "error", err, "method", req.Method, "path", req.Path)
			}
		})
	}
}

func releaseKey(store IdempotencyStore, req model.IdempotencyRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := store.Release(ctx, req.UserID, req.Key, req.LockToken); err != nil {
		slog.Error("release idempotency key", "error", err, "method", req.Method, "path", req.Path)
	}
}

func replay(w http.ResponseWriter, stored *model.StoredResponse) {
	if stored == nil {
		writeIdempotencyError(w, http.StatusInternalServerError, "stored response is unavailable")
		return
	}
	for name, values := range stored.Headers {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	w.Header().Set(IdempotentReplayedHeader, "true")
	w.WriteHeader(stored.Status)
	_, _ = w.Write(stored.Body)
}

func unsafeMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

func validIdempotencyKey(key string) bool {
	if key == "" || len(key) > maxIdempotencyKeyLength {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return false
		}
	}
	return true
}

// requestFingerprint identifies a request by method, path and body. JSON bodies
// are compared by content, so key order and whitespace do not matter.
func requestFingerprint(method, path, contentType string, body []byte) string {
	hash := sha256.New()
	hash.Write([]byte(method))
	hash.Write([]byte{0})
	hash.Write([]byte(path))
	hash.Write([]byte{0})
	hash.Write(canonicalBody(contentType, body))
	return hex.EncodeToString(hash.Sum(nil))
}

func canonicalBody(contentType string, body []byte) []byte {
	if !strings.Contains(strings.ToLower(contentType), "json") || len(bytes.TrimSpace(body)) == 0 {
		return body
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return body
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return body
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return body
	}
	return canonical
}

func newLockToken() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func writeIdempotencyError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// responseRecorder passes the response to the client and keeps a copy.
type responseRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	body        bytes.Buffer
}

func (r *responseRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.wroteHeader = true
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *responseRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	r.body.Write(data)
	return r.ResponseWriter.Write(data)
}

func (r *responseRecorder) statusCode() int {
	if !r.wroteHeader {
		return http.StatusOK
	}
	return r.status
}
