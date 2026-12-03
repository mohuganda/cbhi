package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/ratelimit"
)

// maxLoginBody bounds how much of a login request is buffered to read the
// account identifier. Genuine login bodies are a few hundred bytes.
const maxLoginBody = 8 << 10

// ClientIP resolves the address a request should be attributed to.
//
// X-Real-IP is honoured only when the direct peer is a trusted proxy (the
// bundled nginx overwrites that header with the address it saw). Otherwise
// clients could choose their own rate-limit key, so the peer address is used.
// X-Forwarded-For is deliberately ignored: its left-hand entries are
// client-controlled.
func ClientIP(r *http.Request, trusted []netip.Prefix) string {
	peer := peerAddr(r.RemoteAddr)
	if !peer.IsValid() {
		return r.RemoteAddr
	}
	if containsAddr(trusted, peer) {
		if forwarded, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
			return forwarded.Unmap().String()
		}
	}
	return peer.String()
}

// RateLimitByIP limits every request per client IP. Requests to paths in
// exempt (exact match) are not counted.
func RateLimitByIP(limiter *ratelimit.Limiter, trusted []netip.Prefix, exempt ...string) func(http.Handler) http.Handler {
	skip := make(map[string]struct{}, len(exempt))
	for _, path := range exempt {
		skip[path] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := skip[r.URL.Path]; !ok {
				if allowed, wait := limiter.Allow("ip:" + ClientIP(r, trusted)); !allowed {
					writeRateLimited(w, wait)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitByUser limits authenticated requests per user. It must run after
// Authenticate; unauthenticated requests pass through unchanged.
func RateLimitByUser(limiter *ratelimit.Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if principal, ok := PrincipalFromContext(r.Context()); ok {
				if allowed, wait := limiter.Allow("user:" + strconv.FormatInt(principal.UserID, 10)); !allowed {
					writeRateLimited(w, wait)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitLogin protects the login endpoint with two buckets: one per client
// IP that every attempt spends, and one per account identifier that only
// failed attempts (401 responses) spend, which slows password guessing
// against one account even when it is spread across many addresses.
func RateLimitLogin(perIP, perAccount *ratelimit.Limiter, trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if allowed, wait := perIP.Allow("login-ip:" + ClientIP(r, trusted)); !allowed {
				writeRateLimited(w, wait)
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxLoginBody))
			if err != nil {
				writeAuthError(w, http.StatusRequestEntityTooLarge, "request body is too large")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			var credentials struct {
				Identifier string `json:"identifier"`
			}
			// Malformed bodies are rejected by the handler; they simply have
			// no account bucket.
			_ = json.Unmarshal(body, &credentials)
			account := strings.ToLower(strings.TrimSpace(credentials.Identifier))
			if account == "" {
				next.ServeHTTP(w, r)
				return
			}
			key := "login-account:" + account
			if allowed, wait := perAccount.Allow(key); !allowed {
				writeRateLimited(w, wait)
				return
			}
			recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(recorder, r)
			if recorder.status != http.StatusUnauthorized {
				perAccount.Refund(key)
			}
		})
	}
}

func writeRateLimited(w http.ResponseWriter, wait time.Duration) {
	seconds := int(math.Ceil(wait.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeAuthError(w, http.StatusTooManyRequests, "too many requests; please try again in "+humanWait(seconds))
}

func humanWait(seconds int) string {
	count, unit := seconds, "second"
	if seconds >= 120 {
		count, unit = (seconds+59)/60, "minute"
	}
	if count != 1 {
		unit += "s"
	}
	return strconv.Itoa(count) + " " + unit
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(status int) {
	if !s.wroteHeader {
		s.status, s.wroteHeader = status, true
	}
	s.ResponseWriter.WriteHeader(status)
}

func (s *statusRecorder) Write(body []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(body)
}

func peerAddr(remote string) netip.Addr {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return addr.Unmap()
}

func containsAddr(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
