package config_test

import (
	"math"
	"net/netip"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/ratelimit"
)

func clearRateLimitEnv(t *testing.T) {
	for _, name := range []string{
		"RATE_LIMIT_ENABLED", "RATE_LIMIT_TRUSTED_PROXIES",
		"RATE_LIMIT_IP_RATE", "RATE_LIMIT_IP_BURST", "RATE_LIMIT_USER_RATE", "RATE_LIMIT_USER_BURST",
		"RATE_LIMIT_LOGIN_IP_RATE", "RATE_LIMIT_LOGIN_IP_BURST", "RATE_LIMIT_LOGIN_ACCOUNT_RATE", "RATE_LIMIT_LOGIN_ACCOUNT_BURST",
	} {
		t.Setenv(name, "")
	}
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestRateLimitDefaults(t *testing.T) {
	clearRateLimitEnv(t)
	limits, err := config.LoadRateLimits()
	if err != nil {
		t.Fatal(err)
	}
	if !limits.Enabled || len(limits.TrustedProxies) != 0 {
		t.Fatalf("unexpected defaults: %+v", limits)
	}
	want := map[string]struct {
		got   ratelimit.Rule
		rate  float64
		burst int
	}{
		"ip":            {limits.PerIP, 30, 120},
		"user":          {limits.PerUser, 15, 60},
		"login ip":      {limits.LoginPerIP, 120.0 / 3600, 30},
		"login account": {limits.LoginPerAccount, 10.0 / 3600, 5},
	}
	for name, w := range want {
		if !approx(w.got.Rate, w.rate) || w.got.Burst != w.burst {
			t.Errorf("%s: got %+v, want rate %v burst %d", name, w.got, w.rate, w.burst)
		}
	}
}

func TestRateLimitOverridesAndDisable(t *testing.T) {
	clearRateLimitEnv(t)
	t.Setenv("RATE_LIMIT_USER_RATE", "90/15m")
	t.Setenv("RATE_LIMIT_USER_BURST", "7")
	t.Setenv("RATE_LIMIT_TRUSTED_PROXIES", " 172.16.0.0/12, 10.1.2.3 ,::1")
	limits, err := config.LoadRateLimits()
	if err != nil {
		t.Fatal(err)
	}
	if !approx(limits.PerUser.Rate, 0.1) || limits.PerUser.Burst != 7 {
		t.Fatalf("user rule = %+v", limits.PerUser)
	}
	wantProxies := []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("10.1.2.3/32"), netip.MustParsePrefix("::1/128")}
	if len(limits.TrustedProxies) != len(wantProxies) {
		t.Fatalf("proxies = %v", limits.TrustedProxies)
	}
	for i, p := range wantProxies {
		if limits.TrustedProxies[i] != p {
			t.Fatalf("proxy %d = %v, want %v", i, limits.TrustedProxies[i], p)
		}
	}

	t.Setenv("RATE_LIMIT_ENABLED", "false")
	t.Setenv("RATE_LIMIT_USER_RATE", "nonsense") // ignored when disabled
	limits, err = config.LoadRateLimits()
	if err != nil || limits.Enabled || limits.PerIP.Enabled() {
		t.Fatalf("disabled config = %+v, %v", limits, err)
	}
}

func TestRateLimitRejectsInvalidValues(t *testing.T) {
	for name, value := range map[string]string{
		"RATE_LIMIT_ENABLED":         "maybe",
		"RATE_LIMIT_IP_RATE":         "30",
		"RATE_LIMIT_USER_RATE":       "0/s",
		"RATE_LIMIT_LOGIN_IP_RATE":   "5/fortnight",
		"RATE_LIMIT_LOGIN_IP_BURST":  "-1",
		"RATE_LIMIT_IP_BURST":        "lots",
		"RATE_LIMIT_TRUSTED_PROXIES": "nginx",
	} {
		t.Run(name, func(t *testing.T) {
			clearRateLimitEnv(t)
			t.Setenv(name, value)
			if _, err := config.LoadRateLimits(); err == nil {
				t.Fatalf("%s=%q was accepted", name, value)
			}
		})
	}
}
