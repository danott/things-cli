package things

import (
	"strings"
	"testing"
	"time"
)

func TestParseCompletedAt(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	morning := time.Date(2026, 11, 25, 9, 30, 0, 0, ny)
	evening := time.Date(2026, 11, 25, 18, 0, 0, 0, ny)
	cases := []struct {
		in   string
		now  time.Time
		want string
	}{
		{"2026-11-22", evening, "2026-11-22T12:00:00-05:00"},
		{"yesterday", morning, "2026-11-24T12:00:00-05:00"},
		{"2026-11-25", morning, "2026-11-25T09:30:00-05:00"}, // noon hasn't come
		{"2026-11-25", evening, "2026-11-25T12:00:00-05:00"},
		{"2026-11-20T08:15", evening, "2026-11-20T08:15:00-05:00"},
		{"2026-11-20T15:00:00Z", evening, "2026-11-20T10:00:00-05:00"},
	}
	for _, c := range cases {
		got, err := ParseCompletedAt(c.in, c.now)
		if err != nil {
			t.Errorf("%s: %v", c.in, err)
			continue
		}
		if s := got.In(ny).Format(time.RFC3339); s != c.want {
			t.Errorf("%s = %s, want %s", c.in, s, c.want)
		}
	}
	for _, bad := range []string{"2026-11-26", "2026-11-25T19:00", "tomorrow", "11/20", "2026-11-31"} {
		if _, err := ParseCompletedAt(bad, evening); err == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
}

func TestFinishScript(t *testing.T) {
	at := time.Date(2026, 11, 22, 12, 0, 0, 0, time.FixedZone("EST", -5*3600))
	notes := "Old\n\nWent \"fine\""
	got := FinishTodo(`ab"c`, FinishOptions{Status: StatusCompleted, Notes: &notes, At: &at}).String()
	want := `const item = Application("Things3").toDos.byId("ab\"c");
item.notes = "Old\n\nWent \"fine\"";
item.status = "completed";
item.completionDate = new Date("2026-11-22T12:00:00-05:00");
"ok";`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	got = FinishProject("P", FinishOptions{Status: StatusCanceled, At: &at}).String()
	if !strings.Contains(got, `.projects.byId("P")`) || !strings.Contains(got, `item.status = "canceled";`) ||
		!strings.Contains(got, "item.cancellationDate = new Date(") || strings.Contains(got, "notes") {
		t.Errorf("project cancel script:\n%s", got)
	}
}
