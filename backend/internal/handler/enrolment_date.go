package handler

import (
	"strings"
	"time"
)

var eastAfricaTime = time.FixedZone("EAT", 3*60*60)

// enrolmentStartDate is today's date in Uganda (EAT), comparable with dates
// from parseDate. Enrolments always start on it: a client-supplied
// effective_date is ignored, so cover cannot be back-dated (which would also
// select an older, possibly cheaper premium) or future-dated.
func enrolmentStartDate() time.Time {
	year, month, day := time.Now().In(eastAfricaTime).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// enrolmentStatuses are the statuses staff may give an enrolment (Task 62).
// Only active gives cover, and only when the premium is paid.
var enrolmentStatuses = map[string]bool{"active": true, "inactive": true, "suspended": true}

const enrolmentStatusError = "status must be active, inactive or suspended"

// normaliseEnrolmentStatus trims and lower-cases status, and reports whether
// it is an allowed enrolment status.
func normaliseEnrolmentStatus(status string) (string, bool) {
	status = strings.ToLower(strings.TrimSpace(status))
	return status, enrolmentStatuses[status]
}
