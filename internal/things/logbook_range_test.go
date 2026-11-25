package things

import (
	"testing"
	"time"
)

func TestParseLogbookRangeDayBounds(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	cases := []struct {
		until string
		want  string
	}{
		{"2026-11-01", "2026-11-02T00:00:00-05:00"}, // DST ends: a 25-hour day
		{"2026-03-08", "2026-03-09T00:00:00-04:00"}, // DST starts: a 23-hour day
		{"2026-11-16", "2026-11-17T00:00:00-05:00"},
	}
	for _, c := range cases {
		_, to, err := ParseLogbookRange("", c.until, time.Now().In(ny), time.Monday)
		if err != nil {
			t.Fatal(err)
		}
		if got := to.Format(time.RFC3339); got != c.want {
			t.Errorf("--until %s ends at %s, want %s", c.until, got, c.want)
		}
	}

	from, to, err := ParseLogbookRange("2026-11-01", "2026-11-01", time.Now().In(ny), time.Monday)
	if err != nil {
		t.Fatal(err)
	}
	if got := from.Format(time.RFC3339); got != "2026-11-01T00:00:00-04:00" {
		t.Errorf("--since 2026-11-01 starts at %s", got)
	}
	late := time.Date(2026, 11, 1, 23, 59, 59, 500_000_000, ny)
	if !(timeToUnix(late) >= timeToUnix(*from) && timeToUnix(late) < timeToUnix(*to)) {
		t.Errorf("a stop at %s falls outside [%s, %s)", late, from, to)
	}
	if to.Sub(*from) != 25*time.Hour {
		t.Errorf("2026-11-01 is %s long, want 25h", to.Sub(*from))
	}
}

func TestParseLogbookRangeErrors(t *testing.T) {
	for _, c := range [][2]string{{"2026-11-22", "2026-11-16"}, {"fortnight", ""}, {"", "2026-13-01"}} {
		if _, _, err := ParseLogbookRange(c[0], c[1], time.Now(), time.Monday); err == nil {
			t.Errorf("ParseLogbookRange(%q, %q) succeeded, want an error", c[0], c[1])
		}
	}
	if _, _, err := ParseLogbookRange("2026-11-16", "2026-11-16", time.Now(), time.Monday); err != nil {
		t.Errorf("a one-day range failed: %v", err)
	}
}
