package model

import (
	"errors"
	"time"
)

var (
	ErrCoverEndBeforeStart         = errors.New("cover end date cannot precede the cover start date")
	ErrCoverOutsidePackagePeriod   = errors.New("cover must start and end within the package validity period")
	ErrCoverOutsidePrincipalPeriod = errors.New("dependant cover must start and end within the principal member's cover period")
)

// ValidateCoverPeriod checks that the cover [start, end] lies within the
// enclosing period [windowStart, windowEnd]. A nil end means open-ended cover,
// and a nil windowEnd means the enclosing period never expires. Open-ended
// cover is therefore rejected when the enclosing period has an end date.
// outside is returned when the cover does not fit the enclosing period.
func ValidateCoverPeriod(start time.Time, end *time.Time, windowStart time.Time, windowEnd *time.Time, outside error) error {
	start, windowStart = dateOnly(start), dateOnly(windowStart)
	if end != nil && dateOnly(*end).Before(start) {
		return ErrCoverEndBeforeStart
	}
	if start.Before(windowStart) {
		return outside
	}
	if windowEnd == nil {
		return nil
	}
	limit := dateOnly(*windowEnd)
	if start.After(limit) || end == nil || dateOnly(*end).After(limit) {
		return outside
	}
	return nil
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
