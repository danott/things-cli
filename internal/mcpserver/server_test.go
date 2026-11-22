package mcpserver

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danott/things-cli/internal/things"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeThings is a Store whose todos change when the server opens a
// things:/// URL, as Things would.
type fakeThings struct {
	todos  map[string]*things.Todo
	opened []string
	// ignore makes it drop writes, as Things does with an unknown tag.
	ignore bool
}

func newFake(todos ...things.Todo) *fakeThings {
	f := &fakeThings{todos: map[string]*things.Todo{}}
	for i := range todos {
		f.todos[todos[i].ID] = &todos[i]
	}
	return f
}

func (f *fakeThings) open(raw string) error {
	f.opened = append(f.opened, raw)
	if f.ignore {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	q := u.Query()
	switch u.Path {
	case "/add":
		now := time.Now()
		f.todos["new"] = &things.Todo{ID: "new", Name: q.Get("title"), Status: things.StatusOpen,
			Notes: q.Get("notes"), TagNames: q.Get("tags"), CreationDate: &now}
	case "/update":
		t := f.todos[q.Get("id")]
		if add := q.Get("append-notes"); add != "" {
			// Things puts a line break between the notes and what's appended.
			if t.Notes != "" {
				t.Notes += "\n"
			}
			t.Notes += add
		}
		if add := q.Get("add-tags"); add != "" {
			t.TagNames = strings.Trim(t.TagNames+","+add, ",")
		}
		if q.Get("completed") == "true" {
			t.Status = things.StatusCompleted
		}
	case "/json":
		var cmds []struct {
			ID         string `json:"id"`
			Attributes struct {
				Title     string   `json:"title"`
				Notes     *string  `json:"notes"`
				Tags      []string `json:"tags"`
				Checklist []struct {
					Attributes struct {
						Title     string `json:"title"`
						Completed bool   `json:"completed"`
					} `json:"attributes"`
				} `json:"checklist-items"`
			} `json:"attributes"`
		}
		if err := json.Unmarshal([]byte(q.Get("data")), &cmds); err != nil {
			return err
		}
		for _, c := range cmds {
			t := f.todos[c.ID]
			if c.Attributes.Title != "" {
				t.Name = c.Attributes.Title
			}
			if c.Attributes.Notes != nil {
				t.Notes = *c.Attributes.Notes
			}
			if c.Attributes.Tags != nil {
				t.TagNames = strings.Join(c.Attributes.Tags, ",")
			}
			t.ChecklistItems = nil
			for _, item := range c.Attributes.Checklist {
				status := things.StatusOpen
				if item.Attributes.Completed {
					status = things.StatusCompleted
				}
				t.ChecklistItems = append(t.ChecklistItems, things.ChecklistItem{Name: item.Attributes.Title, Status: status})
			}
		}
	}
	return nil
}

func (f *fakeThings) GetTodo(id string) (*things.Todo, error) {
	if t, ok := f.todos[id]; ok {
		copy := *t
		return &copy, nil
	}
	return nil, &notFound{id}
}

type notFound struct{ id string }

func (e *notFound) Error() string { return "todo not found: " + e.id }

func (f *fakeThings) NewestTodoTitled(title string, since time.Time) (*things.Todo, error) {
	for _, t := range f.todos {
		if t.Name == title && t.CreationDate != nil && !t.CreationDate.Before(since) {
			return f.GetTodo(t.ID)
		}
	}
	return nil, nil
}

func (f *fakeThings) all() []things.Todo {
	var todos []things.Todo
	for _, t := range f.todos {
		todos = append(todos, *t)
	}
	return todos
}

func (f *fakeThings) ListProjects() ([]things.Project, error) {
	return []things.Project{{ID: "p1", Name: "Work", TagNames: "a,b"}}, nil
}
func (f *fakeThings) ListAreas() ([]things.Area, error)                    { return nil, nil }
func (f *fakeThings) ListTodos(string) ([]things.Todo, error)              { return f.all(), nil }
func (f *fakeThings) ListTodosWithCompleted(string) ([]things.Todo, error) { return f.all(), nil }
func (f *fakeThings) ListProjectTodos(string) ([]things.Todo, error)       { return f.all(), nil }
func (f *fakeThings) ListProjectTodosWithCompleted(string) ([]things.Todo, error) {
	return f.all(), nil
}
func (f *fakeThings) ListAreaTodos(string) ([]things.Todo, error)              { return f.all(), nil }
func (f *fakeThings) ListAreaTodosWithCompleted(string) ([]things.Todo, error) { return f.all(), nil }
func (f *fakeThings) ListTagTodos(string) ([]things.Todo, error)               { return f.all(), nil }
func (f *fakeThings) ListTagTodosWithCompleted(string) ([]things.Todo, error)  { return f.all(), nil }

// connect starts the server on the fake and returns a client session.
func connect(t *testing.T, f *fakeThings) *mcp.ClientSession {
	t.Helper()
	srv := New(Options{
		Store:     f,
		Open:      f.open,
		AuthToken: func() (string, error) { return "token", nil },
		Version:   "test",
		Timeout:   100 * time.Millisecond,
		Interval:  time.Millisecond,
	})
	serverT, clientT := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	cs, err := client.Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call runs a tool and returns its text and whether it was an error.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var text []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text = append(text, tc.Text)
		}
	}
	return strings.Join(text, "\n"), res.IsError
}

func TestListsTools(t *testing.T) {
	cs := connect(t, newFake())
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	want := "add_tag append_note complete_todo get_todo list_areas list_projects list_todos remove_tag write_todo"
	slices.Sort(names)
	if got := strings.Join(names, " "); got != want {
		t.Errorf("tools = %s, want %s", got, want)
	}
}

func TestListTodosFiltersByTag(t *testing.T) {
	f := newFake(
		things.Todo{ID: "a", Name: "Ready one", Status: things.StatusOpen, TagNames: "Ready,Work"},
		things.Todo{ID: "b", Name: "Not ready", Status: things.StatusOpen, TagNames: "Work"},
	)
	cs := connect(t, f)
	text, isErr := call(t, cs, "list_todos", map[string]any{"project": "Work", "tag": "Ready"})
	if isErr || !strings.Contains(text, `"Ready one"`) || strings.Contains(text, "Not ready") {
		t.Errorf("list_todos = %s", text)
	}
}

func TestListTodosNeedsOneSource(t *testing.T) {
	cs := connect(t, newFake())
	if _, isErr := call(t, cs, "list_todos", map[string]any{}); !isErr {
		t.Error("no project, area, view or tag: want an error")
	}
	if _, isErr := call(t, cs, "list_todos", map[string]any{"project": "A", "area": "B"}); !isErr {
		t.Error("project and area: want an error")
	}
	if _, isErr := call(t, cs, "list_todos", map[string]any{"view": "trash"}); !isErr {
		t.Error("trash view: want an error")
	}
}

func TestGetTodoIsMarkdown(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "Write tests", Status: things.StatusOpen, Notes: "Soon.",
		ChecklistItems: []things.ChecklistItem{{Name: "One", Status: things.StatusCompleted}}})
	text, _ := call(t, connect(t, f), "get_todo", map[string]any{"id": "a"})
	for _, want := range []string{"id: a\n", "# Write tests\n", "Soon.", "- [x] One"} {
		if !strings.Contains(text, want) {
			t.Errorf("get_todo missing %q:\n%s", want, text)
		}
	}
}

func TestWriteTodoUpdatesTheWholeTodo(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "Old", Status: things.StatusOpen, Notes: "Old notes", TagNames: "Work"})
	doc := "---\nid: a\nstatus: open\ntags: \n---\n\n# New\n\n- [ ] First\n- [x] Second\n"
	text, isErr := call(t, connect(t, f), "write_todo", map[string]any{"markdown": doc})
	if isErr {
		t.Fatalf("write_todo: %s", text)
	}
	got := f.todos["a"]
	if got.Name != "New" || got.Notes != "" || got.TagNames != "" || len(got.ChecklistItems) != 2 {
		t.Errorf("todo = %+v", got)
	}
	if !strings.Contains(text, "- [x] Second") {
		t.Errorf("answer isn't the new document:\n%s", text)
	}
}

func TestWriteTodoCreatesWithoutID(t *testing.T) {
	f := newFake()
	text, isErr := call(t, connect(t, f), "write_todo", map[string]any{"markdown": "---\ntags: Ready\n---\n\n# Brand new\n\nNotes.\n"})
	if isErr || !strings.Contains(text, "id: new\n") {
		t.Fatalf("write_todo = %s", text)
	}
	if !strings.Contains(f.opened[0], "things:///add?") {
		t.Errorf("opened %s", f.opened[0])
	}
}

func TestWriteTodoNeedsATitle(t *testing.T) {
	if _, isErr := call(t, connect(t, newFake()), "write_todo", map[string]any{"markdown": "No heading here"}); !isErr {
		t.Error("want an error")
	}
}

func TestAppendNoteAddsABlankLine(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen, Notes: "First"})
	if text, isErr := call(t, connect(t, f), "append_note", map[string]any{"id": "a", "text": "Second"}); isErr {
		t.Fatal(text)
	}
	if got := f.todos["a"].Notes; got != "First\n\nSecond" {
		t.Errorf("notes = %q", got)
	}
}

func TestTagsChangeOneAtATime(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen, TagNames: "Ready,Work"})
	cs := connect(t, f)
	call(t, cs, "remove_tag", map[string]any{"id": "a", "tag": "Ready"})
	call(t, cs, "add_tag", map[string]any{"id": "a", "tag": "Working"})
	if got := f.todos["a"].TagNames; got != "Work,Working" {
		t.Errorf("tags = %q", got)
	}
}

func TestRemovingTheLastTagClearsThem(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen, TagNames: "Ready"})
	call(t, connect(t, f), "remove_tag", map[string]any{"id": "a", "tag": "Ready"})
	if got := f.todos["a"].TagNames; got != "" {
		t.Errorf("tags = %q", got)
	}
}

func TestUnappliedWriteIsAnError(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen})
	f.ignore = true
	text, isErr := call(t, connect(t, f), "add_tag", map[string]any{"id": "a", "tag": "Nope"})
	if !isErr || !strings.Contains(text, "already exist") {
		t.Errorf("add_tag = %v %s", isErr, text)
	}
}

func TestCompleteTodo(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen})
	call(t, connect(t, f), "complete_todo", map[string]any{"id": "a"})
	if f.todos["a"].Status != things.StatusCompleted {
		t.Error("not completed")
	}
}

func TestUnknownTodoIsAnError(t *testing.T) {
	if _, isErr := call(t, connect(t, newFake()), "complete_todo", map[string]any{"id": "nope"}); !isErr {
		t.Error("want an error")
	}
}
