package middleware_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/ratelimit"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

var dockerProxies = []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name, remote, realIP, want string
	}{
		{"untrusted peer cannot choose its key", "203.0.113.9:5000", "10.9.9.9", "203.0.113.9"},
		{"trusted proxy forwards client", "172.18.0.3:41000", "198.51.100.7", "198.51.100.7"},
		{"trusted proxy without header", "172.18.0.3:41000", "", "172.18.0.3"},
		{"trusted proxy with garbage header", "172.18.0.3:41000", "not-an-ip", "172.18.0.3"},
		{"ipv4-mapped ipv6 peer", "[::ffff:203.0.113.9]:5000", "", "203.0.113.9"},
		{"ipv6 peer", "[2001:db8::1]:5000", "", "2001:db8::1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tc.remote
			r.Header.Set("X-Forwarded-For", "1.2.3.4") // always ignored
			if tc.realIP != "" {
				r.Header.Set("X-Real-IP", tc.realIP)
			}
			if got := middleware.ClientIP(r, dockerProxies); got != tc.want {
				t.Fatalf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestRateLimitByIPReturns429WithRetryAfter(t *testing.T) {
	h := middleware.RateLimitByIP(ratelimit.New(ratelimit.Rule{Rate: 0.5, Burst: 2}), nil, "/health")(okHandler())
	request := func(path, remote string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.RemoteAddr = remote
		return serve(h, r)
	}
	for i := 0; i < 2; i++ {
		if res := request("/api", "203.0.113.1:1"); res.Code != http.StatusNoContent {
			t.Fatalf("request %d: got %d", i+1, res.Code)
		}
	}
	res := request("/api", "203.0.113.1:2")
	if res.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", res.Code)
	}
	if got := res.Header().Get("Retry-After"); got != "2" {
		t.Fatalf("Retry-After = %q, want 2", got)
	}
	var body map[string]string
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || !strings.Contains(body["error"], "too many requests") {
		t.Fatalf("unexpected body %v (%v)", body, err)
	}
	if res := request("/api", "203.0.113.2:1"); res.Code != http.StatusNoContent {
		t.Fatalf("another client was limited: %d", res.Code)
	}
	if res := request("/health", "203.0.113.1:3"); res.Code != http.StatusNoContent {
		t.Fatalf("exempt path was limited: %d", res.Code)
	}
}

func TestRateLimitByUserKeysOnPrincipal(t *testing.T) {
	tokens, tokenFor := testTokens(t)
	h := middleware.Authenticate(tokens)(middleware.RateLimitByUser(ratelimit.New(ratelimit.Rule{Rate: 0.001, Burst: 1}))(okHandler()))
	request := func(userID int64) int {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer "+tokenFor(userID))
		return serve(h, r).Code
	}
	if code := request(1); code != http.StatusNoContent {
		t.Fatalf("first request: %d", code)
	}
	if code := request(1); code != http.StatusTooManyRequests {
		t.Fatalf("second request for same user: %d, want 429", code)
	}
	if code := request(2); code != http.StatusNoContent {
		t.Fatalf("other user was limited: %d", code)
	}
}

func loginHandler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		var credentials struct{ Identifier, Password string }
		_ = json.Unmarshal(body, &credentials) // the handler must still see the full body
		if credentials.Password == "correct" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	})
}

func login(h http.Handler, remote, identifier, password string) int {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"`+identifier+`","password":"`+password+`"}`))
	r.RemoteAddr = remote
	return serve(h, r).Code
}

func TestRateLimitLoginChargesAccountOnlyForFailures(t *testing.T) {
	unlimited := ratelimit.New(ratelimit.Rule{})
	perAccount := ratelimit.New(ratelimit.Rule{Rate: 0.001, Burst: 2})
	h := middleware.RateLimitLogin(unlimited, perAccount, nil)(loginHandler(t))

	for i := 0; i < 5; i++ { // successful logins never use up the account bucket
		if code := login(h, "203.0.113.1:1", "alice", "correct"); code != http.StatusOK {
			t.Fatalf("successful login %d: %d", i+1, code)
		}
	}
	// Two failures from different IPs, with different casing, exhaust the bucket.
	if code := login(h, "203.0.113.1:1", "Alice", "wrong"); code != http.StatusUnauthorized {
		t.Fatalf("failure 1: %d", code)
	}
	if code := login(h, "198.51.100.1:1", " alice ", "wrong"); code != http.StatusUnauthorized {
		t.Fatalf("failure 2: %d", code)
	}
	if code := login(h, "192.0.2.1:1", "alice", "correct"); code != http.StatusTooManyRequests {
		t.Fatalf("locked account: %d, want 429", code)
	}
	if code := login(h, "192.0.2.1:1", "bob", "wrong"); code != http.StatusUnauthorized {
		t.Fatalf("other account was limited: %d", code)
	}
}

func TestRateLimitLoginPerIPCountsEveryAttempt(t *testing.T) {
	perIP := ratelimit.New(ratelimit.Rule{Rate: 0.001, Burst: 2})
	h := middleware.RateLimitLogin(perIP, ratelimit.New(ratelimit.Rule{}), nil)(loginHandler(t))
	login(h, "203.0.113.1:1", "a", "correct")
	login(h, "203.0.113.1:1", "b", "correct")
	if code := login(h, "203.0.113.1:1", "c", "correct"); code != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", code)
	}
}

func TestRateLimitLoginRejectsOversizedBody(t *testing.T) {
	h := middleware.RateLimitLogin(ratelimit.New(ratelimit.Rule{}), ratelimit.New(ratelimit.Rule{}), nil)(loginHandler(t))
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"`+strings.Repeat("a", 9<<10)+`"}`))
	if code := serve(h, r).Code; code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d, want 413", code)
	}
}

func testTokens(t *testing.T) (*service.TokenManager, func(int64) string) {
	t.Helper()
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	return tokens, func(userID int64) string {
		token, err := tokens.Issue(model.Principal{UserID: userID, UserUUID: "uuid", Username: "user"})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
}
