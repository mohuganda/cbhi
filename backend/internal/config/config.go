package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/ratelimit"
)

// DefaultNationalities are the East African Community partner states offered
// as member nationalities when NATIONALITIES is not set. UGANDA is required
// because member registration defaults to it and applies Ugandan NIN rules.
const DefaultNationalities = "UGANDA,KENYA,TANZANIA,RWANDA,BURUNDI,SOUTH SUDAN,DEMOCRATIC REPUBLIC OF THE CONGO,SOMALIA"

const maxNationalities = 300

var nationalityPattern = regexp.MustCompile(`^[A-Z][A-Z .'-]{1,63}$`)

type Config struct {
	Environment    string
	HTTPAddr       string
	DatabaseURL    string
	JWTSecret      string
	AccessTokenTTL time.Duration
	// DormantAccountDays deactivates accounts with no sign-in for this many days; 0 turns it off.
	DormantAccountDays int
	Nationalities      []string
	RateLimits         RateLimits
}

// RateLimits configures the API's token bucket limiters. A zero value
// disables rate limiting.
type RateLimits struct {
	Enabled bool
	// TrustedProxies are peers whose X-Real-IP header identifies the client.
	TrustedProxies  []netip.Prefix
	PerIP           ratelimit.Rule
	PerUser         ratelimit.Rule
	LoginPerIP      ratelimit.Rule
	LoginPerAccount ratelimit.Rule
}

func Load() (Config, error) {
	cfg := Config{
		Environment: envOrDefault("APP_ENV", "development"),
		HTTPAddr:    envOrDefault("HTTP_ADDR", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET must be at least 32 characters")
	}
	if cfg.Environment == "production" && (cfg.JWTSecret == "development-only-change-this-secret" || cfg.JWTSecret == "REPLACE_WITH_OUTPUT_OF_OPENSSL_RAND_HEX_32") {
		return Config{}, errors.New("JWT_SECRET must be a unique production secret")
	}
	ttl, err := time.ParseDuration(envOrDefault("ACCESS_TOKEN_TTL", "15m"))
	if err != nil || ttl <= 0 {
		return Config{}, errors.New("ACCESS_TOKEN_TTL must be a positive duration")
	}
	cfg.AccessTokenTTL = ttl
	nationalities, err := ParseNationalities(envOrDefault("NATIONALITIES", DefaultNationalities))
	if err != nil {
		return Config{}, err
	}
	cfg.Nationalities = nationalities
	limits, err := LoadRateLimits()
	if err != nil {
		return Config{}, err
	}
	cfg.RateLimits = limits
	dormant, err := strconv.Atoi(envOrDefault("DORMANT_ACCOUNT_DAYS", "90"))
	if err != nil || dormant < 0 || dormant > 3650 {
		return Config{}, errors.New("DORMANT_ACCOUNT_DAYS must be a whole number from 0 (off) to 3650")
	}
	cfg.DormantAccountDays = dormant
	return cfg, nil
}

// LoadRateLimits reads the RATE_LIMIT_* variables. Rates are "<count>/<period>"
// where period is a Go duration or one of s, m, h (for example "30/s" or
// "120/h"); bursts are positive integers.
func LoadRateLimits() (RateLimits, error) {
	enabled, err := strconv.ParseBool(envOrDefault("RATE_LIMIT_ENABLED", "true"))
	if err != nil {
		return RateLimits{}, errors.New("RATE_LIMIT_ENABLED must be true or false")
	}
	if !enabled {
		return RateLimits{}, nil
	}
	limits := RateLimits{Enabled: true}
	if limits.TrustedProxies, err = ParseTrustedProxies(os.Getenv("RATE_LIMIT_TRUSTED_PROXIES")); err != nil {
		return RateLimits{}, err
	}
	rules := []struct {
		target      *ratelimit.Rule
		name        string
		rate, burst string
	}{
		{&limits.PerIP, "RATE_LIMIT_IP", "30/s", "120"},
		{&limits.PerUser, "RATE_LIMIT_USER", "15/s", "60"},
		{&limits.LoginPerIP, "RATE_LIMIT_LOGIN_IP", "120/h", "30"},
		{&limits.LoginPerAccount, "RATE_LIMIT_LOGIN_ACCOUNT", "10/h", "5"},
	}
	for _, rule := range rules {
		if *rule.target, err = parseRule(rule.name, envOrDefault(rule.name+"_RATE", rule.rate), envOrDefault(rule.name+"_BURST", rule.burst)); err != nil {
			return RateLimits{}, err
		}
	}
	return limits, nil
}

func parseRule(name, rate, burst string) (ratelimit.Rule, error) {
	count, period, ok := strings.Cut(strings.TrimSpace(rate), "/")
	n, err := strconv.ParseFloat(strings.TrimSpace(count), 64)
	if !ok || err != nil || n <= 0 {
		return ratelimit.Rule{}, fmt.Errorf("%s_RATE must look like 30/s or 120/h", name)
	}
	period = strings.TrimSpace(period)
	if period != "" && (period[0] < '0' || period[0] > '9') {
		period = "1" + period
	}
	duration, err := time.ParseDuration(period)
	if err != nil || duration <= 0 {
		return ratelimit.Rule{}, fmt.Errorf("%s_RATE period must be a positive duration such as s, m, h or 15m", name)
	}
	size, err := strconv.Atoi(strings.TrimSpace(burst))
	if err != nil || size <= 0 {
		return ratelimit.Rule{}, fmt.Errorf("%s_BURST must be a positive integer", name)
	}
	return ratelimit.Rule{Rate: n / duration.Seconds(), Burst: size}, nil
}

// ParseTrustedProxies reads a comma-separated list of IP addresses or CIDR
// prefixes. An empty value trusts no proxy.
func ParseTrustedProxies(value string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			addr, err := netip.ParseAddr(part)
			if err != nil {
				return nil, fmt.Errorf("RATE_LIMIT_TRUSTED_PROXIES entry %q is not an IP address or CIDR prefix", part)
			}
			addr = addr.Unmap()
			prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(part)
		if err != nil {
			return nil, fmt.Errorf("RATE_LIMIT_TRUSTED_PROXIES entry %q is not an IP address or CIDR prefix", part)
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

// ParseNationalities reads a comma-separated country list. Names are trimmed
// and upper-cased; the list must be non-empty, free of blanks and duplicates,
// use letters, spaces, full stops, apostrophes or hyphens, and include UGANDA.
func ParseNationalities(value string) ([]string, error) {
	parts := strings.Split(value, ",")
	if len(parts) > maxNationalities {
		return nil, fmt.Errorf("NATIONALITIES must list at most %d countries", maxNationalities)
	}
	nationalities := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for index, part := range parts {
		name := strings.Join(strings.Fields(strings.ToUpper(part)), " ")
		if name == "" {
			return nil, fmt.Errorf("NATIONALITIES entry %d is empty; separate countries with single commas", index+1)
		}
		if !nationalityPattern.MatchString(name) {
			return nil, fmt.Errorf("NATIONALITIES entry %q must be 2-64 characters of letters, spaces, full stops, apostrophes or hyphens", name)
		}
		if _, duplicate := seen[name]; duplicate {
			return nil, fmt.Errorf("NATIONALITIES lists %q more than once", name)
		}
		seen[name] = struct{}{}
		nationalities = append(nationalities, name)
	}
	if _, ok := seen["UGANDA"]; !ok {
		return nil, errors.New("NATIONALITIES must include UGANDA")
	}
	return nationalities, nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
