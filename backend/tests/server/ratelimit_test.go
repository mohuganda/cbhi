package server_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/ratelimit"
	"github.com/moh-uganda/cbhi/backend/internal/server"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

func limitedServer(limits config.RateLimits) (http.Handler, *service.TokenManager) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	return server.New(":0", nil, tokens, []string{"UGANDA"}, limits, 0).Handler, tokens
}

func send(h http.Handler, method, path, remote string, configure func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	r.RemoteAddr = remote
	if configure != nil {
		configure(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestServerLimitsPerClientIPBehindTrustedProxy(t *testing.T) {
	h, _ := limitedServer(config.RateLimits{
		Enabled:        true,
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")},
		PerIP:          ratelimit.Rule{Rate: 0.001, Burst: 2},
	})
	viaNginx := func(client string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("X-Real-IP", client) }
	}
	for i := 0; i < 2; i++ {
		if res := send(h, http.MethodGet, "/api/v1/status", "172.18.0.5:4000", viaNginx("198.51.100.1")); res.Code != http.StatusUnauthorized {
			t.Fatalf("request %d: got %d", i+1, res.Code)
		}
	}
	if res := send(h, http.MethodGet, "/api/v1/status", "172.18.0.5:4000", viaNginx("198.51.100.1")); res.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", res.Code)
	}
	// Other browsers behind the same nginx have their own buckets.
	if res := send(h, http.MethodGet, "/api/v1/status", "172.18.0.5:4000", viaNginx("198.51.100.2")); res.Code != http.StatusUnauthorized {
		t.Fatalf("second client: got %d", res.Code)
	}
	// Health checks are never limited.
	for i := 0; i < 5; i++ {
		if res := send(h, http.MethodGet, "/health", "172.18.0.5:4000", viaNginx("198.51.100.1")); res.Code == http.StatusTooManyRequests {
			t.Fatal("/health was rate limited")
		}
	}
}

func TestServerLimitsLoginPerIP(t *testing.T) {
	h, _ := limitedServer(config.RateLimits{Enabled: true, LoginPerIP: ratelimit.Rule{Rate: 0.001, Burst: 3}})
	for i := 0; i < 3; i++ {
		if res := send(h, http.MethodPost, "/api/v1/auth/login", "203.0.113.4:1", nil); res.Code == http.StatusTooManyRequests {
			t.Fatalf("attempt %d limited early", i+1)
		}
	}
	res := send(h, http.MethodPost, "/api/v1/auth/login", "203.0.113.4:1", nil)
	if res.Code != http.StatusTooManyRequests || res.Header().Get("Retry-After") == "" {
		t.Fatalf("got %d (Retry-After %q), want 429 with Retry-After", res.Code, res.Header().Get("Retry-After"))
	}
}

func TestServerLimitsAuthenticatedUserBeforeAccountLookup(t *testing.T) {
	h, tokens := limitedServer(config.RateLimits{Enabled: true, PerUser: ratelimit.Rule{Rate: 0.001, Burst: 1}})
	token, err := tokens.Issue(model.Principal{UserID: 42, UserUUID: "u", Roles: []string{model.RoleSchemeAdministrator}})
	if err != nil {
		t.Fatal(err)
	}
	auth := func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
	// With no database the account check answers 503, proving the request got past the limiter.
	if res := send(h, http.MethodGet, "/api/v1/status", "203.0.113.5:1", auth); res.Code != http.StatusServiceUnavailable {
		t.Fatalf("first request: got %d", res.Code)
	}
	for _, path := range []string{"/api/v1/status", "/api/v1/schemes"} {
		if res := send(h, http.MethodGet, path, "198.51.100.9:1", auth); res.Code != http.StatusTooManyRequests {
			t.Fatalf("%s: got %d, want 429 for the same user from another IP", path, res.Code)
		}
	}
}

func TestServerWithoutRateLimitsNeverThrottles(t *testing.T) {
	h, _ := limitedServer(config.RateLimits{})
	for i := 0; i < 200; i++ {
		if res := send(h, http.MethodGet, "/api/v1/status", "203.0.113.6:1", nil); res.Code == http.StatusTooManyRequests {
			t.Fatal("disabled limits throttled a request")
		}
	}
}
