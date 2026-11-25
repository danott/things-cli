package things

import (
	"fmt"
	"time"
)

// ParseLogbookRange turns --since and --until days (YYYY-MM-DD, either may be
// empty) into a half-open range of local time: from is midnight at the start
// of since, and to is midnight at the start of the day after until. Days are
// stepped with AddDate, so a DST day is as long as it really is.
func ParseLogbookRange(since, until string, loc *time.Location) (from, to *time.Time, err error) {
	if since != "" {
		t, err := time.ParseInLocation("2006-01-02", since, loc)
		if err != nil {
			return nil, nil, fmt.Errorf("--since: invalid date %q (want YYYY-MM-DD)", since)
		}
		from = &t
	}
	if until != "" {
		t, err := time.ParseInLocation("2006-01-02", until, loc)
		if err != nil {
			return nil, nil, fmt.Errorf("--until: invalid date %q (want YYYY-MM-DD)", until)
		}
		next := t.AddDate(0, 0, 1)
		to = &next
	}
	if from != nil && to != nil && !from.Before(*to) {
		return nil, nil, fmt.Errorf("--since %s is after --until %s", since, until)
	}
	return from, to, nil
}
