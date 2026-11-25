package things

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// HorizonForms lists the horizons ResolveHorizon accepts, for help and errors.
const HorizonForms = "today, yesterday, this-week, last-week, this-month, last-month, " +
	"this-year, last-year, Nd (the last N days, today included), YYYY-MM-DD, YYYY-MM or YYYY"

var nDays = regexp.MustCompile(`^([1-9][0-9]*)d$`)

// ResolveHorizon turns a named horizon into a half-open range of local days
// [start, end) in now's location, and a label for it such as "Last week".
// Weeks start on weekStart. Days are stepped with AddDate, never 24h, so DST
// days keep their real length.
func ResolveHorizon(spec string, now time.Time, weekStart time.Weekday) (start, end time.Time, label string, err error) {
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	day := func(t time.Time, days int) time.Time { return t.AddDate(0, 0, days) }
	weekBegin := day(today, -((int(today.Weekday()) - int(weekStart) + 7) % 7))
	monthBegin := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	yearBegin := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, loc)

	switch spec {
	case "today":
		return today, day(today, 1), "Today", nil
	case "yesterday":
		return day(today, -1), today, "Yesterday", nil
	case "this-week":
		return weekBegin, day(weekBegin, 7), "This week", nil
	case "last-week":
		return day(weekBegin, -7), weekBegin, "Last week", nil
	case "this-month":
		return monthBegin, monthBegin.AddDate(0, 1, 0), "This month", nil
	case "last-month":
		return monthBegin.AddDate(0, -1, 0), monthBegin, "Last month", nil
	case "this-year":
		return yearBegin, yearBegin.AddDate(1, 0, 0), "This year", nil
	case "last-year":
		return yearBegin.AddDate(-1, 0, 0), yearBegin, "Last year", nil
	}
	if m := nDays.FindStringSubmatch(spec); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil || n > 100000 {
			return start, end, "", fmt.Errorf("horizon %q is too long", spec)
		}
		return day(today, 1-n), day(today, 1), fmt.Sprintf("Last %d days", n), nil
	}
	if t, err := time.ParseInLocation("2006-01-02", spec, loc); err == nil {
		return t, day(t, 1), spec, nil
	}
	if t, err := time.ParseInLocation("2006-01", spec, loc); err == nil {
		return t, t.AddDate(0, 1, 0), spec, nil
	}
	if len(spec) == 4 && !strings.HasPrefix(spec, "0") {
		if t, err := time.ParseInLocation("2006", spec, loc); err == nil {
			return t, t.AddDate(1, 0, 0), spec, nil
		}
	}
	return start, end, "", fmt.Errorf("unknown horizon %q: use %s", spec, HorizonForms)
}

// LastDay is the last day in a half-open range ending at end.
func LastDay(end time.Time) time.Time { return end.AddDate(0, 0, -1) }
