package model_test

import (
	"errors"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

func TestValidateCoverPeriod(t *testing.T) {
	day := func(s string) time.Time {
		v, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	ptr := func(s string) *time.Time { v := day(s); return &v }
	outside := model.ErrCoverOutsidePackagePeriod
	for _, tc := range []struct {
		name        string
		start       string
		end         *time.Time
		windowStart string
		windowEnd   *time.Time
		want        error
	}{
		{"within bounded window", "2026-02-01", ptr("2026-12-31"), "2026-01-01", ptr("2026-12-31"), nil},
		{"same-day cover", "2026-02-01", ptr("2026-02-01"), "2026-01-01", ptr("2026-12-31"), nil},
		{"open-ended in open window", "2026-02-01", nil, "2026-01-01", nil, nil},
		{"bounded in open window", "2026-02-01", ptr("2030-01-01"), "2026-01-01", nil, nil},
		{"end before start", "2026-02-01", ptr("2026-01-31"), "2026-01-01", nil, model.ErrCoverEndBeforeStart},
		{"starts before window", "2025-12-31", ptr("2026-06-30"), "2026-01-01", ptr("2026-12-31"), outside},
		{"ends after window", "2026-02-01", ptr("2027-01-01"), "2026-01-01", ptr("2026-12-31"), outside},
		{"starts after window", "2027-01-02", ptr("2027-02-01"), "2026-01-01", ptr("2026-12-31"), outside},
		{"open-ended in bounded window", "2026-02-01", nil, "2026-01-01", ptr("2026-12-31"), outside},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := model.ValidateCoverPeriod(day(tc.start), tc.end, day(tc.windowStart), tc.windowEnd, outside)
			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}
