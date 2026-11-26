package output

import (
	"strings"
	"testing"
	"time"

	"github.com/danott/things-cli/internal/things"
)

func evening(name string) things.Todo {
	return things.Todo{Name: name, StartBucket: things.StartBucketEvening}
}

func render(todos []things.Todo, opts ListOptions) (text, md string) {
	var a, b strings.Builder
	PrintTodosText(&a, todos, opts)
	PrintTodosMarkdown(&b, todos, opts)
	return a.String(), b.String()
}

func TestEveningHeaderInToday(t *testing.T) {
	today := []things.Todo{{Name: "A"}, {Name: "B"}, evening("C"), evening("D")}
	text, md := render(today, ListOptions{EveningHeader: true})
	if strings.Count(text, "This Evening") != 1 || strings.Index(text, "This Evening") > strings.Index(text, "C") || strings.Index(text, "This Evening") < strings.Index(text, "B") {
		t.Errorf("text:\n%s", text)
	}
	if strings.Count(md, "## This Evening") != 1 || strings.Index(md, "## This Evening") > strings.Index(md, "- [ ] C") {
		t.Errorf("markdown:\n%s", md)
	}
}

func TestNoEveningHeaderElsewhere(t *testing.T) {
	// Anytime and project lists come in index order, so evening todos
	// interleave; completed ones keep their bucket too.
	interleaved := []things.Todo{{Name: "A"}, evening("B"), {Name: "C"}, {Name: "D"}, evening("E"), {Name: "F"}}
	done := []things.Todo{
		{Name: "X", Status: things.StatusCompleted, StartBucket: things.StartBucketEvening},
		{Name: "Y", Status: things.StatusCompleted, StartBucket: things.StartBucketEvening},
	}
	for _, todos := range [][]things.Todo{interleaved, done} {
		text, md := render(todos, ListOptions{})
		if strings.Contains(text, "This Evening") || strings.Contains(md, "This Evening") {
			t.Errorf("header outside Today:\n%s\n%s", text, md)
		}
	}
}

func TestEmptyListsPrintEmptyArrays(t *testing.T) {
	var b strings.Builder
	_ = PrintTodosJSON(&b, nil)
	_ = PrintProjectsJSON(&b, nil)
	_ = PrintAreasJSON(&b, nil)
	_ = PrintTagsJSON(&b, nil)
	if got := b.String(); got != "[]\n[]\n[]\n[]\n" {
		t.Errorf("got %q", got)
	}
}

func TestUpcomingByDay(t *testing.T) {
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.Local)
	d := func(days int) *time.Time { v := now.AddDate(0, 0, days); return &v }
	todos := []things.Todo{
		{Name: "A", ActivationDate: d(1)}, {Name: "B", ActivationDate: d(1)}, {Name: "C", ActivationDate: d(3)},
		{Name: "D", ActivationDate: d(20)}, {Name: "E", ActivationDate: d(60)}, {Name: "F"},
	}
	var b strings.Builder
	PrintTodosMarkdown(&b, todos, ListOptions{ByDay: true, Now: now})
	want := "## Tomorrow\n\n- [ ] A\n- [ ] B\n\n## Sat 2026-11-28\n\n- [ ] C\n\n## December\n\n- [ ] D\n\n## 2027\n\n- [ ] E\n\n## Later\n\n- [ ] F\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}
