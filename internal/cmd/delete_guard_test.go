package cmd

import (
	"strings"
	"testing"

	"github.com/danott/things-cli/internal/things"
)

func TestGuardDelete(t *testing.T) {
	var ran []string
	runDelete = func(s things.Script) error { ran = append(ran, s.String()); return nil }
	t.Cleanup(func() { runDelete = func(s things.Script) error { return s.Run() } })
	script := things.DeleteTag("T1")
	summary := tagSummary("Ready", things.Usage{OpenTodos: 3, FinishedTodos: 19, Projects: 1, ChildTags: 2})

	var out strings.Builder
	if err := guardDelete(&out, summary, script, false, false); err != errNeedsYes || len(ran) != 0 {
		t.Errorf("without --yes: err %v, ran %v", err, ran)
	}
	if !strings.Contains(out.String(), "22 todos (3 open, 19 completed or canceled), 1 project, 0 areas") ||
		!strings.Contains(out.String(), "2 child tags") {
		t.Errorf("summary = %q", out.String())
	}

	out.Reset()
	if err := guardDelete(&out, summary, script, false, true); err != nil || len(ran) != 0 || !strings.Contains(out.String(), `delete tag id "T1"`) {
		t.Errorf("--dry-run: err %v, ran %v, out %q", err, ran, out.String())
	}

	if err := guardDelete(&out, summary, script, true, false); err != nil || len(ran) != 1 || ran[0] != script.String() {
		t.Errorf("--yes: err %v, ran %v", err, ran)
	}
}

func TestAreaSummary(t *testing.T) {
	got := areaSummary("Wellness", things.Usage{Projects: 3, OpenTodos: 7, FinishedTodos: 41})
	want := `Deleting area "Wellness" moves 3 projects and 48 todos (41 completed or canceled) to the Trash.`
	if !strings.HasPrefix(got, want) {
		t.Errorf("got %q", got)
	}
}
