package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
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
	Nationalities  []string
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
	return cfg, nil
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
