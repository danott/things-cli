package output

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danott/things-cli/internal/things"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/")

// golden compares got with testdata/<name>, or rewrites it with -update.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/output -update to create it)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the golden file:\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func sampleTodos() []things.Todo {
	at := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	future := time.Date(2099, 1, 2, 0, 0, 0, 0, time.UTC)
	return []things.Todo{
		{ID: "t1", Name: "Buy tiles", Status: things.StatusOpen, Start: "anytime", TagNames: "Errand",
			ProjectID: "p1", ProjectName: "Kitchen", HeadingID: "h1", HeadingName: "Tiles", CreationDate: &at,
			Notes: "Grey, 20cm.", ChecklistItems: []things.ChecklistItem{{ID: "c1", Name: "Measure", Status: things.StatusCompleted}}},
		{ID: "t2", Name: "Call plumber", Status: things.StatusOpen, Start: "anytime", ActivationDate: &future,
			Reminder: "09:00", ProjectID: "p1", ProjectName: "Kitchen", HeadingID: "h1", HeadingName: "Tiles", CreationDate: &at},
		{ID: "t3", Name: "Old idea", Status: things.StatusCanceled, Start: "someday", CancellationDate: &at, CreationDate: &at},
	}
}

func renderTo(f func(*strings.Builder)) string {
	var b strings.Builder
	f(&b)
	return b.String()
}

func TestGoldenTodos(t *testing.T) {
	todos := sampleTodos()
	golden(t, "todos.txt", renderTo(func(b *strings.Builder) { PrintTodosText(b, todos, ListOptions{Verbose: true}) }))
	golden(t, "todos.md", renderTo(func(b *strings.Builder) { PrintTodosMarkdown(b, todos, ListOptions{}) }))
	golden(t, "todos.json", renderTo(func(b *strings.Builder) { _ = PrintTodosJSON(b, todos) }))
	golden(t, "todo.md", renderTo(func(b *strings.Builder) { PrintTodo(b, &todos[0]) }))
	golden(t, "todo.json", renderTo(func(b *strings.Builder) { _ = PrintTodoJSON(b, &todos[0]) }))
}

func TestGoldenProjectsAreasTags(t *testing.T) {
	projects := []things.Project{
		{ID: "p1", Name: "Kitchen", Status: things.StatusOpen, AreaName: "Home", TagNames: "Big", Notes: "The remodel."},
		{ID: "p2", Name: "Taxes", Status: things.StatusCompleted},
	}
	areas := []things.Area{{ID: "a1", Name: "Home"}, {ID: "a2", Name: "Work"}}
	tags := []things.Tag{{ID: "g1", Name: "Errand"}, {ID: "g2", Name: "Phone", ParentTag: "Errand"}}
	golden(t, "projects.txt", renderTo(func(b *strings.Builder) { PrintProjectsText(b, projects, true) }))
	golden(t, "projects.md", renderTo(func(b *strings.Builder) { PrintProjectsMarkdown(b, projects) }))
	golden(t, "projects.json", renderTo(func(b *strings.Builder) { _ = PrintProjectsJSON(b, projects) }))
	page := projects[0]
	page.Progress = &things.Progress{Done: 27, Total: 34}
	page.Headings = []things.Heading{{ID: "h1", Name: "Tiles"}, {ID: "h2", Name: "Empty"}}
	page.Todos = []things.Todo{{ID: "t0", Name: "Pick a style"}, {ID: "t1", Name: "Buy tiles", HeadingID: "h1"}}
	page.LoggedCount = 27
	golden(t, "project.md", renderTo(func(b *strings.Builder) { PrintProject(b, &page) }))
	golden(t, "project.json", renderTo(func(b *strings.Builder) { _ = PrintProjectJSON(b, &projects[0]) }))
	golden(t, "areas.txt", renderTo(func(b *strings.Builder) { PrintAreasText(b, areas, false) }))
	golden(t, "areas.md", renderTo(func(b *strings.Builder) { PrintAreasMarkdown(b, areas) }))
	golden(t, "areas.json", renderTo(func(b *strings.Builder) { _ = PrintAreasJSON(b, areas) }))
	golden(t, "tags.txt", renderTo(func(b *strings.Builder) { PrintTagsText(b, tags, true) }))
	golden(t, "tags.md", renderTo(func(b *strings.Builder) { PrintTagsMarkdown(b, tags) }))
	golden(t, "tags.json", renderTo(func(b *strings.Builder) { _ = PrintTagsJSON(b, tags) }))
}
