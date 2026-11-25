package output

import (
	"strings"
	"testing"
	"time"

	"github.com/danott/things-cli/internal/things"
)

func TestPrintLogbookText(t *testing.T) {
	at := func(s string) *time.Time {
		v, _ := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
		return &v
	}
	todos := []things.Todo{
		{ID: "a", Name: "Renew passport", Status: things.StatusCompleted, CompletionDate: at("2026-11-22 18:00"),
			StartBucket: things.StartBucketEvening, HeadingID: "h", HeadingName: "Errands"},
		{ID: "p", Name: "Kitchen Remodel", Status: things.StatusCompleted, CompletionDate: at("2026-11-22 10:00"), IsProject: true},
		{ID: "c", Name: "Plan the week", Status: things.StatusCanceled, CancellationDate: at("2026-11-22 09:00")},
		{ID: "b", Name: "Call the bank", Status: things.StatusCompleted, CompletionDate: at("2026-11-21 12:00")},
	}
	var b strings.Builder
	PrintLogbookText(&b, todos, false)
	want := `Sun 2026-11-22

x Renew passport
x Kitchen Remodel (project)
- Plan the week

Sat 2026-11-21

x Call the bank
`
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}

	b.Reset()
	PrintLogbookText(&b, todos[:1], true)
	if b.String() != "Sun 2026-11-22\n\nx Renew passport  a\n" {
		t.Errorf("verbose = %q", b.String())
	}
}
