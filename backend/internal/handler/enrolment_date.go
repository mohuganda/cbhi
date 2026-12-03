package handler

import "time"

var eastAfricaTime = time.FixedZone("EAT", 3*60*60)

// enrolmentStartDate is today's date in Uganda (EAT), comparable with dates
// from parseDate. Enrolments always start on it: a client-supplied
// effective_date is ignored, so cover cannot be back-dated (which would also
// select an older, possibly cheaper premium) or future-dated.
func enrolmentStartDate() time.Time {
	year, month, day := time.Now().In(eastAfricaTime).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
