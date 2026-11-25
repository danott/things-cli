package things

import (
	"fmt"
	"time"
)

// ParseCompletedAt reads a completion date in local time: YYYY-MM-DD,
// YYYY-MM-DDTHH:MM, RFC3339, or yesterday. A day alone means 12:00 that day,
// or now when that's today and 12:00 hasn't come yet. A time later than now
// is refused: Things ignores a future completion date without saying so.
func ParseCompletedAt(s string, now time.Time) (time.Time, error) {
	loc := now.Location()
	noonOf := func(day time.Time) time.Time {
		noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, loc)
		if noon.After(now) && sameDay(noon, now) {
			return now
		}
		return noon
	}
	var t time.Time
	switch {
	case s == "yesterday":
		t = noonOf(now.AddDate(0, 0, -1))
	case len(s) == len("2006-01-02"):
		day, err := time.ParseInLocation("2006-01-02", s, loc)
		if err != nil {
			return t, completedAtError(s)
		}
		t = noonOf(day)
	case len(s) == len("2006-01-02T15:04"):
		v, err := time.ParseInLocation("2006-01-02T15:04", s, loc)
		if err != nil {
			return t, completedAtError(s)
		}
		t = v
	default:
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return t, completedAtError(s)
		}
		t = v
	}
	if t.After(now) {
		return t, fmt.Errorf("completion date %s is in the future", t.Format(time.RFC3339))
	}
	return t, nil
}

func completedAtError(s string) error {
	return fmt.Errorf("can't read completion date %q: use YYYY-MM-DD, YYYY-MM-DDTHH:MM, RFC3339 or yesterday", s)
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// CompletionDateParam formats t for the URL scheme's completion-date, with
// its zone offset: Things ignores a date without one.
func CompletionDateParam(t time.Time) string { return t.Format(time.RFC3339) }
