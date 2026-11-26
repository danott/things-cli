package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danott/things-cli/internal/things"
	"github.com/danott/things-cli/internal/things/thingstest"
)

// harness runs commands against a fixture database, with stub `open`,
// `osascript`, `security` and `pgrep` first on PATH. The stubs only log
// their arguments, so no test reaches Things or the Keychain.
type harness struct {
	t   *testing.T
	f   *thingstest.DB
	log string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	f := thingstest.New(t)
	f.Area("area", "Home", 0)
	f.Tag("ready", "Ready", "")
	f.Task(thingstest.Task{UUID: "proj", Title: "Kitchen", Type: thingstest.Project, Area: "area", Start: 1})
	f.Task(thingstest.Task{UUID: "inbox1", Title: "Inbox one", Start: 0})
	f.Task(thingstest.Task{UUID: "today1", Title: "Today one", Start: 1, StartDate: thingstest.Days(0)})
	f.Task(thingstest.Task{UUID: "any1", Title: "Tile the floor", Start: 1, Project: "proj", Notes: "Grey"})
	f.Task(thingstest.Task{UUID: "some1", Title: "Someday one", Start: 2})
	f.TaskTag("any1", "ready")

	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	for _, name := range []string{"open", "osascript", "security", "pgrep"} {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> '" + log + "'\n"
		if name == "security" {
			script += "exit 44\n" // no Keychain entry
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("THINGS_AUTH_TOKEN", "test")

	path := f.Path
	openDB = func() (*things.DB, error) { return things.OpenDBAt(path) }
	t.Cleanup(func() { openDB = things.OpenDB; db = nil })
	return &harness{t: t, f: f, log: log}
}

// run executes one command line and returns its stdout and error.
func (h *harness) run(args ...string) (string, error) {
	h.t.Helper()
	db = nil
	root := NewRootCmd("test")
	var out, errOut strings.Builder
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

// calls is what the stubs were asked to run.
func (h *harness) calls() string {
	b, _ := os.ReadFile(h.log)
	return string(b)
}

func TestViewsAsJSON(t *testing.T) {
	h := newHarness(t)
	for view, want := range map[string]string{"inbox": "inbox1", "today": "today1", "anytime": "any1", "someday": "some1"} {
		out, err := h.run(view, "--json")
		if err != nil {
			t.Fatalf("%s: %v", view, err)
		}
		var todos []things.Todo
		if err := json.Unmarshal([]byte(out), &todos); err != nil {
			t.Fatalf("%s: %v\n%s", view, err, out)
		}
		found := false
		for _, td := range todos {
			found = found || td.ID == want
		}
		if !found {
			t.Errorf("%s lacks %s: %s", view, want, out)
		}
	}
	if out, _ := h.run("upcoming", "--json"); strings.TrimSpace(out) != "[]" {
		t.Errorf("empty upcoming = %q", out)
	}
}

func TestTodoShowAndList(t *testing.T) {
	h := newHarness(t)
	out, err := h.run("todo", "show", "Tile the floor")
	if err != nil || !strings.Contains(out, "id: any1") || !strings.Contains(out, "list: Kitchen") {
		t.Errorf("todo show = %v\n%s", err, out)
	}
	out, err = h.run("todo", "list", "--project", "Kitchen", "--tag", "Ready", "-v")
	if err != nil || !strings.Contains(out, "Tile the floor") || !strings.Contains(out, "any1") {
		t.Errorf("todo list = %v\n%s", err, out)
	}
	if _, err := h.run("todo", "list", "--project", "Nope"); err == nil {
		t.Error("an unknown project should fail")
	}
}

func TestTwoCommandsInOneProcess(t *testing.T) {
	h := newHarness(t)
	for range 2 {
		if _, err := h.run("today", "--json"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWritesOpenTheRightURLOrScript(t *testing.T) {
	h := newHarness(t)
	steps := []struct {
		args []string
		want string
	}{
		{[]string{"todo", "add", "Buy milk", "--when", "today", "--no-wait"}, "open -g things:///add?title=Buy%20milk&when=today"},
		{[]string{"todo", "update", "Tile the floor", "--title", "Tile it", "--no-wait"}, "open -g things:///update?auth-token=test&id=any1&title=Tile%20it"},
		{[]string{"todo", "note", "any1", "Went fine"}, "append-notes=%0AWent%20fine"},
		{[]string{"todo", "complete", "any1", "--no-wait"}, `osascript -e tell application "Things3" to set status of to do id "any1" to completed`},
		{[]string{"todo", "move", "any1", "--to", "Inbox", "--no-wait"}, `to list id "TMInboxListSource"`},
		{[]string{"tag", "add", "Errand"}, `make new tag with properties {name:"Errand"}`},
		{[]string{"area", "add", "Work"}, `make new area with properties {name:"Work"}`},
		{[]string{"project", "complete", "Kitchen"}, `set status of project id "proj" to completed`},
		{[]string{"log-completed"}, "log completed now"},
	}
	for _, s := range steps {
		if out, err := h.run(s.args...); err != nil {
			t.Errorf("%v: %v %s", s.args, err, out)
			continue
		}
		if !strings.Contains(h.calls(), s.want) {
			t.Errorf("%v: calls lack %q:\n%s", s.args, s.want, h.calls())
		}
	}
}

func TestDryRunsPrintAndRunNothing(t *testing.T) {
	h := newHarness(t)
	out, err := h.run("todo", "update", "any1", "--deadline", "2026-12-24", "--dry-run")
	if err != nil || !strings.Contains(out, "auth-token=REDACTED") || !strings.Contains(out, "deadline=2026-12-24") {
		t.Errorf("update --dry-run = %v %q", err, out)
	}
	t.Setenv("EDITOR", "true")
	t.Setenv("VISUAL", "true")
	out, err = h.run("todo", "update", "any1", "--edit", "--dry-run")
	if err != nil || strings.TrimSpace(out) != "No changes" {
		t.Errorf("unedited --edit = %v %q", err, out)
	}
	if out, err := h.run("area", "delete", "Home"); err == nil || !strings.Contains(out, "1 project") {
		t.Errorf("area delete without --yes = %v %q", err, out)
	}
	if c := h.calls(); c != "" {
		t.Errorf("dry runs ran %s", c)
	}
}

func TestTrash(t *testing.T) {
	h := newHarness(t)
	h.f.Task(thingstest.Task{UUID: "binned", Title: "Binned", Start: 1, Trashed: true})
	h.f.Task(thingstest.Task{UUID: "bproj", Title: "Old project", Type: thingstest.Project, Start: 1, Trashed: true})
	h.f.Task(thingstest.Task{UUID: "inside", Title: "Inside", Start: 1, Project: "bproj"})
	out, err := h.run("trash", "--json")
	if err != nil || !strings.Contains(out, `"binned"`) || !strings.Contains(out, `"bproj"`) || strings.Contains(out, `"inside"`) {
		t.Errorf("trash = %v %s", err, out)
	}
	out, err = h.run("todo", "show", "binned")
	if err != nil || !strings.Contains(out, "trashed: true") {
		t.Errorf("todo show of a trashed id = %v %s", err, out)
	}
	if _, err := h.run("todo", "show", "Binned"); err == nil {
		t.Error("a title shouldn't find a trashed todo")
	}
	if out, err := h.run("trash", "--empty"); err == nil || !strings.Contains(out, "2 items") {
		t.Errorf("trash --empty without --yes = %v %q", err, out)
	}
	if c := h.calls(); c != "" {
		t.Errorf("ran %s", c)
	}
	if _, err := h.run("trash", "--empty", "--yes"); err != nil || !strings.Contains(h.calls(), "empty trash") {
		t.Errorf("trash --empty --yes: %v %s", err, h.calls())
	}
}
