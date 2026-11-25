package things

import (
	"fmt"
	"time"
)

// ParseLogbookRange turns --since and --until (either may be empty) into a
// half-open range of local time. Each takes any horizon ResolveHorizon
// accepts, such as 2026-11-16 or last-month: from is the start of the since
// horizon and to is the end of the until horizon, which is midnight at the
// start of the day after its last day.
func ParseLogbookRange(since, until string, now time.Time, weekStart time.Weekday) (from, to *time.Time, err error) {
	if since != "" {
		start, _, _, err := ResolveHorizon(since, now, weekStart)
		if err != nil {
			return nil, nil, fmt.Errorf("--since: %w", err)
		}
		from = &start
	}
	if until != "" {
		_, end, _, err := ResolveHorizon(until, now, weekStart)
		if err != nil {
			return nil, nil, fmt.Errorf("--until: %w", err)
		}
		to = &end
	}
	if from != nil && to != nil && !from.Before(*to) {
		return nil, nil, fmt.Errorf("--since %s is after --until %s", since, until)
	}
	return from, to, nil
}
