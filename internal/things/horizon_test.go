package things

import (
	"testing"
	"time"
)

func TestResolveHorizon(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	sunday := time.Date(2026, 11, 22, 15, 4, 0, 0, ny) // a Sunday
	newYear := time.Date(2027, 1, 1, 9, 0, 0, 0, ny)   // a Friday
	dstEnd := time.Date(2026, 11, 1, 12, 0, 0, 0, ny)  // DST ends: 25 hours
	dstStart := time.Date(2026, 3, 8, 12, 0, 0, 0, ny) // DST starts: 23 hours
	day := func(s string) string { return s }

	cases := []struct {
		spec      string
		now       time.Time
		weekStart time.Weekday
		from, to  string // first and last day, inclusive
		label     string
	}{
		{"today", sunday, time.Monday, day("2026-11-22"), "2026-11-22", "Today"},
		{"yesterday", sunday, time.Monday, "2026-11-21", "2026-11-21", "Yesterday"},
		{"this-week", sunday, time.Monday, "2026-11-16", "2026-11-22", "This week"},
		{"last-week", sunday, time.Monday, "2026-11-09", "2026-11-15", "Last week"},
		{"this-week", sunday, time.Sunday, "2026-11-22", "2026-11-28", "This week"},
		{"last-week", sunday, time.Sunday, "2026-11-15", "2026-11-21", "Last week"},
		{"this-month", sunday, time.Monday, "2026-11-01", "2026-11-30", "This month"},
		{"last-month", sunday, time.Monday, "2026-10-01", "2026-10-31", "Last month"},
		{"this-year", sunday, time.Monday, "2026-01-01", "2026-12-31", "This year"},
		{"last-year", sunday, time.Monday, "2025-01-01", "2025-12-31", "Last year"},
		{"7d", sunday, time.Monday, "2026-11-16", "2026-11-22", "Last 7 days"},
		{"30d", sunday, time.Monday, "2026-10-24", "2026-11-22", "Last 30 days"},
		{"1d", sunday, time.Monday, "2026-11-22", "2026-11-22", "Last 1 days"},
		{"2026-11-20", sunday, time.Monday, "2026-11-20", "2026-11-20", "2026-11-20"},
		{"2026-10", sunday, time.Monday, "2026-10-01", "2026-10-31", "2026-10"},
		{"2024-02", sunday, time.Monday, "2024-02-01", "2024-02-29", "2024-02"},
		{"2025", sunday, time.Monday, "2025-01-01", "2025-12-31", "2025"},
		// Year boundaries
		{"last-month", newYear, time.Monday, "2026-12-01", "2026-12-31", "Last month"},
		{"last-week", newYear, time.Monday, "2026-12-21", "2026-12-27", "Last week"},
		{"this-week", newYear, time.Sunday, "2026-12-27", "2027-01-02", "This week"},
		{"yesterday", newYear, time.Monday, "2026-12-31", "2026-12-31", "Yesterday"},
		{"7d", newYear, time.Monday, "2026-12-26", "2027-01-01", "Last 7 days"},
		// DST days
		{"today", dstEnd, time.Monday, "2026-11-01", "2026-11-01", "Today"},
		{"today", dstStart, time.Monday, "2026-03-08", "2026-03-08", "Today"},
		{"2026-11-01", sunday, time.Monday, "2026-11-01", "2026-11-01", "2026-11-01"},
	}
	for _, c := range cases {
		start, end, label, err := ResolveHorizon(c.spec, c.now, c.weekStart)
		if err != nil {
			t.Errorf("%s: %v", c.spec, err)
			continue
		}
		if start.Hour() != 0 || start.Minute() != 0 || end.Hour() != 0 || end.Minute() != 0 {
			t.Errorf("%s: %s – %s doesn't run midnight to midnight", c.spec, start, end)
		}
		got := start.Format("2006-01-02") + ".." + LastDay(end).Format("2006-01-02")
		if want := c.from + ".." + c.to; got != want || label != c.label {
			t.Errorf("%s (now %s, week starts %s) = %s %q, want %s %q", c.spec, c.now.Format("2006-01-02"), c.weekStart, got, label, want, c.label)
		}
	}

	for _, c := range []struct {
		now   time.Time
		hours time.Duration
	}{{dstEnd, 25}, {dstStart, 23}} {
		start, end, _, _ := ResolveHorizon("today", c.now, time.Monday)
		if end.Sub(start) != c.hours*time.Hour {
			t.Errorf("today on %s is %s long, want %dh", c.now.Format("2006-01-02"), end.Sub(start), c.hours)
		}
	}
}

func TestResolveHorizonRejects(t *testing.T) {
	for _, spec := range []string{"fortnight", "0d", "-3d", "2026-13", "2026-02-30", "last-weeks", "", "026"} {
		if _, _, _, err := ResolveHorizon(spec, time.Now(), time.Monday); err == nil {
			t.Errorf("ResolveHorizon(%q) succeeded, want an error", spec)
		}
	}
}
