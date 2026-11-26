package config

import "testing"

func TestProductionRejectsExampleSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://example/database")
	for _, secret := range []string{"development-only-change-this-secret", "REPLACE_WITH_OUTPUT_OF_OPENSSL_RAND_HEX_32"} {
		t.Setenv("JWT_SECRET", secret)
		if _, err := Load(); err == nil {
			t.Fatalf("accepted example secret %q", secret)
		}
	}
	t.Setenv("JWT_SECRET", "unique-production-secret-with-32-characters")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
}

func TestNationalitiesDefaultToEastAfricanCommunity(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example/database")
	t.Setenv("JWT_SECRET", "unique-production-secret-with-32-characters")
	t.Setenv("NATIONALITIES", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Nationalities) != 8 || cfg.Nationalities[0] != "UGANDA" {
		t.Fatalf("unexpected default nationalities %q", cfg.Nationalities)
	}
}

func TestParseNationalitiesNormalizes(t *testing.T) {
	got, err := ParseNationalities(" uganda , Kenya,south   sudan,Côte")
	if err == nil {
		t.Fatalf("accepted non-ASCII letters: %q", got)
	}
	got, err = ParseNationalities(" uganda , Kenya,south   sudan ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"UGANDA", "KENYA", "SOUTH SUDAN"}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func TestParseNationalitiesRejectsInvalidLists(t *testing.T) {
	for name, value := range map[string]string{
		"missing uganda": "KENYA,TANZANIA",
		"empty entry":    "UGANDA,,KENYA",
		"trailing comma": "UGANDA,KENYA,",
		"duplicate":      "UGANDA,KENYA,kenya",
		"invalid chars":  "UGANDA,KENYA;TANZANIA",
		"too short":      "UGANDA,K",
		"digits":         "UGANDA,KENYA1",
	} {
		if _, err := ParseNationalities(value); err == nil {
			t.Errorf("%s: accepted %q", name, value)
		}
	}
}

func TestLoadRejectsInvalidNationalities(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example/database")
	t.Setenv("JWT_SECRET", "unique-production-secret-with-32-characters")
	t.Setenv("NATIONALITIES", "KENYA,TANZANIA")
	if _, err := Load(); err == nil {
		t.Fatal("started without UGANDA in NATIONALITIES")
	}
}
