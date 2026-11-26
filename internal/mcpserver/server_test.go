package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeThings is a Store whose todos change when the server opens a
// things:/// URL, as Things would.
type fakeThings struct {
	todos  map[string]*things.Todo
	opened []string
	// ignore makes it drop writes, as Things does with an unknown tag.
	ignore  bool
	queries []things.TodoQuery
	// created holds projects made through the JSON command.
	created map[string]*things.Project
}

func newFake(todos ...things.Todo) *fakeThings {
	f := &fakeThings{todos: map[string]*things.Todo{}}
	for i := range todos {
		f.todos[todos[i].ID] = &todos[i]
	}
	return f
}

// run applies the one AppleScript the server sends: a move to the Inbox.
func (f *fakeThings) run(s things.AppleScript) error {
	f.opened = append(f.opened, string(s))
	if f.ignore {
		return nil
	}
	for id, t := range f.todos {
		if strings.Contains(string(s), `to do id "`+id+`" to list id "TMInboxListSource"`) {
			t.ProjectID, t.ProjectName, t.AreaID, t.AreaName, t.HeadingID, t.HeadingName, t.Start = "", "", "", "", "", "", "inbox"
		}
	}
	return nil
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
		t := &things.Todo{ID: "new", Name: q.Get("title"), Status: things.StatusOpen,
			Notes: q.Get("notes"), TagNames: q.Get("tags"), CreationDate: &now}
		for _, item := range strings.Split(q.Get("checklist-items"), "\n") {
			if item != "" {
				t.ChecklistItems = append(t.ChecklistItems, things.ChecklistItem{Name: item, Status: things.StatusOpen})
			}
		}
		f.todos["new"] = t
	case "/update":
		t := f.todos[q.Get("id")]
		if add := q.Get("append-notes"); add != "" {
			// Things puts a line break between the notes and what's appended.
			if t.Notes != "" {
				t.Notes += "\n"
			}
			t.Notes += add
		}
		if q.Has("deadline") && q.Get("deadline") == "" {
			t.DueDate = nil
		}
		if add := q.Get("add-tags"); add != "" {
			t.TagNames = strings.Trim(t.TagNames+","+add, ",")
		}
		if q.Get("canceled") == "true" {
			t.Status = things.StatusCanceled
		}
		if id := q.Get("list-id"); id != "" {
			t.ProjectID, t.ProjectName, t.Start = id, "Work", "anytime"
			t.HeadingName = q.Get("heading")
		}
		if d, err := time.ParseInLocation("2006-01-02", q.Get("deadline"), time.Local); err == nil {
			t.DueDate = &d
		}
		if q.Get("completed") == "true" {
			t.Status = things.StatusCompleted
			now := time.Now()
			t.CompletionDate = &now
		}
		// Things ignores a completion date without a zone, or in the future.
		if at, err := time.Parse(time.RFC3339, q.Get("completion-date")); err == nil && t.Status == things.StatusCompleted && !at.After(time.Now()) {
			t.CompletionDate = &at
		}
	case "/json":
		var projects []struct {
			Type       string `json:"type"`
			Attributes struct {
				Title string `json:"title"`
				Items []struct {
					Type       string `json:"type"`
					Attributes struct {
						Title string `json:"title"`
					} `json:"attributes"`
				} `json:"items"`
			} `json:"attributes"`
		}
		if err := json.Unmarshal([]byte(q.Get("data")), &projects); err == nil && len(projects) > 0 && projects[0].Type == "project" {
			p := &things.Project{ID: fmt.Sprintf("new-project-%d", len(f.created)), Name: projects[0].Attributes.Title, Status: things.StatusOpen}
			for i, it := range projects[0].Attributes.Items {
				if it.Type == "heading" {
					p.Headings = append(p.Headings, things.Heading{ID: fmt.Sprint(i), Name: it.Attributes.Title})
				} else {
					p.Todos = append(p.Todos, things.Todo{ID: fmt.Sprint(i), Name: it.Attributes.Title})
				}
			}
			if f.created == nil {
				f.created = map[string]*things.Project{}
			}
			f.created[p.ID] = p
			return nil
		}
		var cmds []struct {
			ID         string `json:"id"`
			Attributes struct {
				Title          string   `json:"title"`
				Notes          *string  `json:"notes"`
				Tags           []string `json:"tags"`
				Completed      bool     `json:"completed"`
				Canceled       bool     `json:"canceled"`
				CompletionDate string   `json:"completion-date"`
				Deadline       string   `json:"deadline"`
				When           string   `json:"when"`
				Checklist      *[]struct {
					Attributes struct {
						Title     string `json:"title"`
						Completed bool   `json:"completed"`
						Canceled  bool   `json:"canceled"`
					} `json:"attributes"`
				} `json:"checklist-items"`
			} `json:"attributes"`
		}
		if err := json.Unmarshal([]byte(q.Get("data")), &cmds); err != nil {
			return err
		}
		// A completion date without a zone makes Things drop the whole payload.
		for _, c := range cmds {
			if d := c.Attributes.CompletionDate; d != "" {
				if _, err := time.Parse(time.RFC3339, d); err != nil {
					return nil
				}
			}
		}
		for _, c := range cmds {
			if c.ID == "" { // a create
				now := time.Now()
				c.ID = "new"
				f.todos[c.ID] = &things.Todo{ID: c.ID, Status: things.StatusOpen, CreationDate: &now}
				if c.Attributes.Completed || c.Attributes.Canceled {
					stop := now
					if at, err := time.Parse(time.RFC3339, c.Attributes.CompletionDate); err == nil && !at.After(now) {
						stop = at
					}
					if c.Attributes.Completed {
						f.todos[c.ID].Status, f.todos[c.ID].CompletionDate = things.StatusCompleted, &stop
					} else {
						f.todos[c.ID].Status, f.todos[c.ID].CancellationDate = things.StatusCanceled, &stop
					}
				}
			}
			t := f.todos[c.ID]
			if c.Attributes.Title != "" {
				t.Name = c.Attributes.Title
			}
			if c.Attributes.Completed {
				t.Status = things.StatusCompleted
			}
			if c.Attributes.Canceled {
				t.Status = things.StatusCanceled
			}
			if c.Attributes.Notes != nil {
				t.Notes = *c.Attributes.Notes
			}
			if c.Attributes.Tags != nil {
				t.TagNames = strings.Join(c.Attributes.Tags, ",")
			}
			if d, err := time.ParseInLocation("2006-01-02", c.Attributes.Deadline, time.Local); err == nil {
				t.DueDate = &d
			}
			if w, reminder, _ := strings.Cut(c.Attributes.When, "@"); w != "" {
				t.Reminder = reminder
				switch w {
				case "anytime", "someday":
					t.ActivationDate, t.Start = nil, w
				default:
					if d, err := time.ParseInLocation("2006-01-02", w, time.Local); err == nil {
						t.ActivationDate, t.Start = &d, "anytime"
					}
				}
			}
			if c.Attributes.Checklist == nil {
				continue // the write left the checklist alone
			}
			t.ChecklistItems = nil
			for _, item := range *c.Attributes.Checklist {
				status := things.StatusOpen
				if item.Attributes.Canceled {
					status = things.StatusCanceled
				} else if item.Attributes.Completed {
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

func (f *fakeThings) TodosTitled(title string) ([]things.Todo, error) {
	var out []things.Todo
	for _, t := range f.todos {
		if t.Name == title {
			out = append(out, *t)
		}
	}
	return out, nil
}

// fakeTags are the tags the fake has; a write naming another fails first.
var fakeTags = []string{"Ready", "Work", "Working", "a", "b", "x", "y"}

// Find matches the fake's todos by name, through the real matcher.
func (f *fakeThings) Find(query string, deep bool) (things.FindResult, error) {
	r := things.FindResult{Lists: []things.FindList{}, Areas: []things.Area{}, Projects: []things.Project{},
		Tags: []things.Tag{}, Todos: []things.FindTodo{}, Logbook: []things.FindTodo{}}
	for _, t := range f.all() {
		if things.Matches(query, t.Name) {
			r.Todos = append(r.Todos, things.FindTodo{Todo: t, Matched: "name"})
		}
	}
	return r, nil
}

func (f *fakeThings) ListTags() ([]things.Tag, error) {
	var tags []things.Tag
	for _, n := range fakeTags {
		tags = append(tags, things.Tag{ID: "tag-" + n, Name: n})
	}
	return tags, nil
}

func (f *fakeThings) all() []things.Todo {
	var todos []things.Todo
	for _, t := range f.todos {
		todos = append(todos, *t)
	}
	return todos
}

// ListLogbook returns finished todos in [Since, Until), newest first.
func (f *fakeThings) ListLogbook(opts things.LogbookOptions) ([]things.Todo, error) {
	var todos []things.Todo
	for _, t := range f.todos {
		stop := t.CompletionDate
		if stop == nil {
			stop = t.CancellationDate
		}
		if stop == nil || (opts.Since != nil && stop.Before(*opts.Since)) || (opts.Until != nil && !stop.Before(*opts.Until)) {
			continue
		}
		if (opts.Status != nil && t.Status != *opts.Status) || (opts.ProjectID != "" && t.ProjectID != opts.ProjectID) {
			continue
		}
		todos = append(todos, *t)
	}
	slices.SortFunc(todos, func(a, b things.Todo) int {
		if c := stopOf(b).Compare(stopOf(a)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return todos, nil
}

func stopOf(t things.Todo) time.Time {
	if t.CompletionDate != nil {
		return *t.CompletionDate
	}
	return *t.CancellationDate
}

// The fake knows one project, Work (p1), one area, Home (a1), and the tags
// Ready, Work and Working; any other name is unknown.
func (f *fakeThings) ProjectsTitled(title string) ([]string, error) {
	var ids []string
	for id, p := range f.created {
		if p.Name == title {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (f *fakeThings) GetProject(s string) (*things.Project, error) {
	if p, ok := f.created[s]; ok {
		c := *p
		return &c, nil
	}
	if s == "Work" || s == "p1" {
		return &things.Project{ID: "p1", Name: "Work"}, nil
	}
	return nil, fmt.Errorf("no project titled %q", s)
}
func (f *fakeThings) ProjectPage(s string) (*things.Project, error) {
	p, err := f.GetProject(s)
	if err != nil {
		return nil, err
	}
	if _, ok := f.created[s]; ok {
		return p, nil
	}
	p.Headings = []things.Heading{{ID: "h1", Name: "Later"}}
	p.Todos = f.all()
	p.LoggedCount = 2
	return p, nil
}

func (f *fakeThings) ResolveArea(s string) (*things.Area, error) {
	if s == "Home" || s == "a1" {
		return &things.Area{ID: "a1", Name: "Home"}, nil
	}
	return nil, fmt.Errorf("no area titled %q", s)
}
func (f *fakeThings) ResolveTag(s string) (*things.Tag, error) {
	for _, name := range []string{"Ready", "Work", "Working"} {
		if s == name || s == "tag-"+name {
			return &things.Tag{ID: "tag-" + name, Name: name}, nil
		}
	}
	return nil, fmt.Errorf("no tag titled %q", s)
}

func (f *fakeThings) ListProjects() ([]things.Project, error) {
	return []things.Project{{ID: "p1", Name: "Work", TagNames: "a,b"}}, nil
}
func (f *fakeThings) ListAreas() ([]things.Area, error) { return nil, nil }

// Todos records the query and filters by tag, as the database does; the
// fake has no views or projects, so every todo is in scope.
func (f *fakeThings) Todos(q things.TodoQuery) ([]things.Todo, error) {
	f.queries = append(f.queries, q)
	var out []things.Todo
	for _, t := range f.all() {
		if q.TagID == "" || slices.Contains(strings.Split(t.TagNames, ","), strings.TrimPrefix(q.TagID, "tag-")) {
			out = append(out, t)
		}
	}
	return out, nil
}

// connect starts the server on the fake and returns a client session.
func connect(t *testing.T, f *fakeThings) *mcp.ClientSession {
	t.Helper()
	srv := New(Options{
		Store:     f,
		Open:      f.open,
		RunScript: f.run,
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
	want := "add_tag append_note cancel_todo change_tags complete_todo create_project find get_project get_todo list_areas list_logbook list_projects list_tags list_todos move_todo remove_tag schedule_todo write_todo"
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

func TestUnknownTagFailsBeforeWriting(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen})
	text, isErr := call(t, connect(t, f), "add_tag", map[string]any{"id": "a", "tag": "Nope"})
	if !isErr || !strings.Contains(text, `no tag "Nope"`) || !strings.Contains(text, "Ready") || len(f.opened) != 0 {
		t.Errorf("add_tag = %v %s, opened %v", isErr, text, f.opened)
	}
}

func TestUnappliedWriteIsAnError(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen})
	f.ignore = true
	text, isErr := call(t, connect(t, f), "add_tag", map[string]any{"id": "a", "tag": "Work"})
	if !isErr || !strings.Contains(text, "Things didn't apply: tags (asked +Work, has none)") {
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

// logbookFake holds finished todos on the days given, each with notes of
// noteBytes, around a fixed now of Wednesday 2026-11-25 at noon.
func logbookFake(noteBytes int, days ...string) (*fakeThings, time.Time) {
	f := newFake()
	for i, d := range days {
		day, _ := time.ParseInLocation("2006-01-02", d, time.Local)
		stop := day.Add(12 * time.Hour)
		t := things.Todo{ID: fmt.Sprintf("t%d", i), Name: fmt.Sprintf("Done on %s", d), Status: things.StatusCompleted,
			CompletionDate: &stop, Notes: strings.Repeat("n", noteBytes)}
		if i%3 == 2 {
			t.Status, t.CompletionDate, t.CancellationDate = things.StatusCanceled, nil, &stop
		}
		f.todos[t.ID] = &t
	}
	now, _ := time.ParseInLocation("2006-01-02 15:04", "2026-11-25 12:00", time.Local)
	return f, now
}

func connectAt(t *testing.T, f *fakeThings, now time.Time) *mcp.ClientSession {
	t.Helper()
	srv := New(Options{
		Store: f, Open: f.open, Version: "test",
		AuthToken:    func() (string, error) { return "token", nil },
		Now:          func() time.Time { return now },
		FirstWeekday: func() time.Weekday { return time.Monday },
	})
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(context.Background(), serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func TestListLogbookDefaultsToTheLastSevenDays(t *testing.T) {
	f, now := logbookFake(0, "2026-11-25", "2026-11-19", "2026-11-18", "2026-11-10")
	text, isErr := call(t, connectAt(t, f, now), "list_logbook", nil)
	if isErr {
		t.Fatal(text)
	}
	if !strings.HasPrefix(text, "2 finished (2 completed, 0 canceled), 2026-11-19 to 2026-11-25\n# Logbook") {
		t.Errorf("summary = %q", text)
	}
	if strings.Contains(text, "2026-11-18") || !strings.Contains(text, "## 2026-11-19") {
		t.Errorf("default window is wrong:\n%s", text)
	}
}

func TestListLogbookMatchesTheCLIMarkdown(t *testing.T) {
	f, now := logbookFake(10, "2026-11-24", "2026-11-23", "2026-11-23")
	text, _ := call(t, connectAt(t, f, now), "list_logbook", map[string]any{"horizon": "this-week"})
	todos, _ := f.ListLogbook(things.LogbookOptions{})
	if _, md, _ := strings.Cut(text, "\n"); md != output.LogbookMarkdown(todos) {
		t.Errorf("markdown = %q\nwant %q", md, output.LogbookMarkdown(todos))
	}
	if !strings.HasPrefix(text, "3 finished (2 completed, 1 canceled)") {
		t.Errorf("summary = %q", text)
	}
}

func TestListLogbookCutsAtWholeDays(t *testing.T) {
	// Each day is about 15,000 bytes, so two fit in the budget and the third doesn't.
	f, now := logbookFake(15000, "2026-11-24", "2026-11-23", "2026-11-22", "2026-11-21")
	text, _ := call(t, connectAt(t, f, now), "list_logbook", map[string]any{"horizon": "this-month"})
	if !strings.Contains(text, "## 2026-11-24") || !strings.Contains(text, "## 2026-11-23") || strings.Contains(text, "## 2026-11-22") {
		t.Errorf("kept the wrong days:\n%.300s", text)
	}
	if !strings.Contains(text, "Days before 2026-11-23 left out: call again with until: 2026-11-22, or include_notes: false.") {
		t.Errorf("no truncation note: %.300s", text)
	}
	if !strings.HasPrefix(text, "4 finished") {
		t.Errorf("the summary should count the whole range: %.100s", text)
	}

	slim, _ := call(t, connectAt(t, f, now), "list_logbook", map[string]any{"horizon": "this-month", "include_notes": false})
	if strings.Contains(slim, "left out") || !strings.Contains(slim, "## 2026-11-21") || strings.Contains(slim, "nnn") {
		t.Errorf("include_notes false should fit every day without notes: %.300s", slim)
	}
}

func TestListLogbookReturnsAnOversizeDayWhole(t *testing.T) {
	f, now := logbookFake(50000, "2026-11-24", "2026-11-23")
	text, _ := call(t, connectAt(t, f, now), "list_logbook", map[string]any{"since": "2026-11-23", "until": "2026-11-24"})
	if !strings.Contains(text, "2026-11-24 alone is") || !strings.Contains(text, "it comes back whole") ||
		strings.Count(text, strings.Repeat("n", 50000)) != 1 {
		t.Errorf("oversize day: %.300s", text)
	}
}

func TestListLogbookEmptyAndBadInput(t *testing.T) {
	f, now := logbookFake(0, "2026-11-10")
	cs := connectAt(t, f, now)
	if text, isErr := call(t, cs, "list_logbook", map[string]any{"horizon": "yesterday"}); isErr || !strings.HasPrefix(text, "Nothing finished, 2026-11-24 to 2026-11-24.") {
		t.Errorf("empty range = %q", text)
	}
	for _, args := range []map[string]any{
		{"horizon": "last-week", "since": "2026-11-01"},
		{"since": "2026-11-22", "until": "2026-11-16"},
		{"since": "not-a-date"},
		{"horizon": "fortnight"},
	} {
		if text, isErr := call(t, cs, "list_logbook", args); !isErr {
			t.Errorf("%v succeeded: %q", args, text)
		}
	}
}

func TestListTodosRefusesUnknownNames(t *testing.T) {
	cs := connect(t, newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen, TagNames: "Ready"}))
	for _, args := range []map[string]any{
		{"project": "Ottonomous"},
		{"area": "Nowhere"},
		{"tag": "Redy"},
		{"project": "Work", "tag": "Nope"},
	} {
		if text, isErr := call(t, cs, "list_todos", args); !isErr {
			t.Errorf("list_todos(%v) = %s, want an error", args, text)
		}
	}
	if text, isErr := call(t, cs, "list_todos", map[string]any{"project": "Work", "tag": "tag-Ready"}); isErr || !strings.Contains(text, `"A"`) {
		t.Errorf("a tag given by id should match by name: %s", text)
	}
}

func TestCompleteTodoWithNoteAndDate(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen, Notes: "Plan"})
	text, isErr := call(t, connect(t, f), "complete_todo", map[string]any{"id": "a", "note": "Went fine", "completed_at": "2026-11-20T09:30"})
	if isErr {
		t.Fatal(text)
	}
	if len(f.opened) != 1 {
		t.Fatalf("want one write, got %v", f.opened)
	}
	q, _ := url.Parse(f.opened[0])
	if got := q.Query(); got.Get("completed") != "true" || got.Get("append-notes") != "\nWent fine" ||
		!strings.HasPrefix(got.Get("completion-date"), "2026-11-20T09:30:00") || strings.HasSuffix(got.Get("completion-date"), ":00") == false {
		t.Errorf("update = %s", f.opened[0])
	}
	a := f.todos["a"]
	if a.Status != things.StatusCompleted || a.Notes != "Plan\n\nWent fine" || a.CompletionDate.Local().Format("2006-01-02") != "2026-11-20" {
		t.Errorf("todo = %+v", a)
	}
}

func TestCompleteTodoRefusesAFutureDate(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen})
	if text, isErr := call(t, connect(t, f), "complete_todo", map[string]any{"id": "a", "completed_at": "2999-01-01"}); !isErr || len(f.opened) != 0 {
		t.Errorf("future date: %s, opened %v", text, f.opened)
	}
}

func TestWriteTodoCreatesAFinishedTodo(t *testing.T) {
	f := newFake()
	doc := "---\nstatus: completed\ncompletion-date: 2026-11-20\n---\n\n# Paired on release\n\nWent well.\n\n- [x] already done\n- [ ] still open\n"
	text, isErr := call(t, connect(t, f), "write_todo", map[string]any{"markdown": doc})
	if isErr {
		t.Fatal(text)
	}
	if len(f.opened) != 1 || !strings.HasPrefix(f.opened[0], "things:///json?") || strings.Contains(f.opened[0], "auth-token") {
		t.Fatalf("opened %v, want one tokenless JSON create", f.opened)
	}
	if !strings.Contains(text, "status: completed") || !strings.Contains(text, "- [x] already done") || !strings.Contains(text, "- [ ] still open") {
		t.Errorf("answer:\n%s", text)
	}
	if d := f.todos["new"].CompletionDate.Local().Format("2006-01-02"); d != "2026-11-20" {
		t.Errorf("completion date = %s", d)
	}
}

func TestWriteTodoCreatesAnOpenTodoThroughTheAddURL(t *testing.T) {
	f := newFake()
	if text, isErr := call(t, connect(t, f), "write_todo", map[string]any{"markdown": "---\nstatus: open\n---\n\n# Plain\n\n- [ ] one\n"}); isErr {
		t.Fatal(text)
	}
	if len(f.opened) != 1 || !strings.HasPrefix(f.opened[0], "things:///add?") {
		t.Errorf("opened %v", f.opened)
	}
}

func TestWriteTodoRefusesABadCompletionDate(t *testing.T) {
	f := newFake()
	for _, doc := range []string{
		"---\ncompletion-date: 2026-11-20\n---\n\n# No status\n",
		"---\nstatus: completed\ncompletion-date: 2999-01-01\n---\n\n# Future\n",
		"---\nstatus: done\n---\n\n# Bad status\n",
	} {
		if text, isErr := call(t, connect(t, f), "write_todo", map[string]any{"markdown": doc}); !isErr {
			t.Errorf("%q: %s", doc, text)
		}
	}
	if len(f.opened) != 0 {
		t.Errorf("opened %v", f.opened)
	}
}

func TestListLogbookScopes(t *testing.T) {
	f, now := logbookFake(0, "2026-11-24", "2026-11-23", "2026-11-22")
	f.todos["t0"].ProjectID = "p1"
	cs := connectAt(t, f, now)
	text, _ := call(t, cs, "list_logbook", map[string]any{"horizon": "this-week", "project": "Work"})
	if !strings.HasPrefix(text, "1 finished") {
		t.Errorf("project scope: %.80s", text)
	}
	text, _ = call(t, cs, "list_logbook", map[string]any{"horizon": "this-month", "status": "canceled"})
	if !strings.HasPrefix(text, "1 finished (0 completed, 1 canceled)") {
		t.Errorf("status scope: %.80s", text)
	}
	for _, args := range []map[string]any{{"project": "Nope"}, {"area": "Nope"}, {"tag": "Nope"}, {"status": "done"}} {
		if text, isErr := call(t, cs, "list_logbook", args); !isErr {
			t.Errorf("%v: %s", args, text)
		}
	}
}

func TestWriteTodoKeepsCanceledItems(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "Trip", Status: things.StatusOpen, ChecklistItems: []things.ChecklistItem{
		{Name: "Pack", Status: things.StatusCompleted}, {Name: "Rent car", Status: things.StatusCanceled}}})
	cs := connect(t, f)
	doc, _ := call(t, cs, "get_todo", map[string]any{"id": "a"})
	doc = strings.Replace(doc, "# Trip", "# Road trip", 1) + "- [ ] Snacks\n"
	if text, isErr := call(t, cs, "write_todo", map[string]any{"markdown": doc}); isErr {
		t.Fatal(text)
	}
	if !strings.Contains(f.opened[0], "%22canceled%22%3Atrue") {
		t.Errorf("write didn't send canceled: %s", f.opened[0])
	}
	if got := f.todos["a"].ChecklistItems[1].Status; got != things.StatusCanceled {
		t.Errorf("Rent car = %s", got)
	}
}

func TestWriteTodoRefusesAnUnknownStatus(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen})
	text, isErr := call(t, connect(t, f), "write_todo", map[string]any{"markdown": "---\nid: a\nstatus: done\n---\n\n# A\n"})
	if !isErr || !strings.Contains(text, "open, completed or canceled") || len(f.opened) != 0 {
		t.Errorf("status: done = %s (opened %v)", text, f.opened)
	}
}

func TestWriteTodoSendsOnlyWhatChanged(t *testing.T) {
	due := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	done := time.Now()
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusCompleted, CompletionDate: &done, Notes: "N", TagNames: "x",
		DueDate: &due, ChecklistItems: []things.ChecklistItem{{Name: "one", Status: things.StatusCompleted}}})
	cs := connect(t, f)
	doc, _ := call(t, cs, "get_todo", map[string]any{"id": "a"})

	if text, isErr := call(t, cs, "write_todo", map[string]any{"markdown": doc}); isErr || len(f.opened) != 0 {
		t.Fatalf("unedited write opened %v: %s", f.opened, text)
	}

	edited := strings.Replace(doc, "deadline: 2026-12-01", "deadline: 2026-12-24", 1)
	text, isErr := call(t, cs, "write_todo", map[string]any{"markdown": edited})
	if isErr || !strings.Contains(text, "deadline: 2026-12-24") {
		t.Fatalf("deadline change answered %s", text)
	}
	data, _ := url.Parse(f.opened[0])
	if got := data.Query().Get("data"); !strings.Contains(got, `"deadline":"2026-12-24"`) ||
		strings.Contains(got, "completed") || strings.Contains(got, "checklist") || strings.Contains(got, "notes") || strings.Contains(got, "tags") {
		t.Errorf("sent %s", got)
	}

	cleared := strings.Replace(doc, "deadline: 2026-12-01", "deadline: ", 1)
	cleared = strings.Replace(cleared, "deadline: 2026-12-24", "deadline: ", 1)
	text, isErr = call(t, cs, "write_todo", map[string]any{"markdown": cleared})
	if isErr || !strings.Contains(text, "deadline: \n") || !strings.Contains(f.opened[len(f.opened)-1], "deadline=&") && !strings.HasSuffix(f.opened[len(f.opened)-1], "deadline=") {
		t.Errorf("clearing the deadline: %v\n%s", f.opened, text)
	}
}

func TestWriteTodoNamesWhatThingsDropped(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen})
	cs := connect(t, f)
	doc, _ := call(t, cs, "get_todo", map[string]any{"id": "a"})
	doc = strings.NewReplacer("when: \n", "when: 2026-12-01\n", "deadline: \n", "deadline: 2026-12-24\n", "list: \n", "list: Work\n").Replace(doc)
	f.ignore = true
	text, isErr := call(t, cs, "write_todo", map[string]any{"markdown": doc})
	for _, want := range []string{"Things didn't apply", "when (asked 2026-12-01, has none)", "deadline (asked 2026-12-24", "list (asked Work"} {
		if !isErr || !strings.Contains(text, want) {
			t.Errorf("want %q in %s", want, text)
		}
	}
}

func TestWriteTodoWithAPaddedTitle(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A ", Status: things.StatusOpen})
	cs := connect(t, f)
	doc, _ := call(t, cs, "get_todo", map[string]any{"id": "a"})
	if text, isErr := call(t, cs, "write_todo", map[string]any{"markdown": doc}); isErr {
		t.Errorf("unedited padded title: %s", text)
	}
	doc = strings.Replace(doc, "status: open", "status: completed", 1)
	if text, isErr := call(t, cs, "write_todo", map[string]any{"markdown": doc}); isErr {
		t.Errorf("padded title, edited: %s", text)
	}
}

func TestWriteTodoChecksNamesFirst(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen})
	cs := connect(t, f)
	for _, doc := range []string{
		"---\ntags: Nope\n---\n\n# New\n",
		"---\nlist: Nowhere\n---\n\n# New\n",
		"---\nid: a\ntags: Nope\n---\n\n# A\n",
		"---\nid: a\nlist: Nowhere\n---\n\n# A\n",
	} {
		text, isErr := call(t, cs, "write_todo", map[string]any{"markdown": doc})
		if !isErr || !strings.Contains(text, "Things has no") {
			t.Errorf("%q: %s", doc, text)
		}
	}
	if len(f.opened) != 0 {
		t.Errorf("opened %v", f.opened)
	}
}

func TestDroppedSecondCreateIsAnError(t *testing.T) {
	f := newFake()
	cs := connect(t, f)
	if text, isErr := call(t, cs, "write_todo", map[string]any{"markdown": "# Same\n"}); isErr {
		t.Fatal(text)
	}
	f.ignore = true
	text, isErr := call(t, cs, "write_todo", map[string]any{"markdown": "# Same\n"})
	if !isErr || !strings.Contains(text, "no new todo") {
		t.Errorf("second create = %s", text)
	}
}

func TestAppendNoteWritesEvenWhenTheNotesEndWithIt(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen, Notes: "Tests still fail"})
	if text, isErr := call(t, connect(t, f), "append_note", map[string]any{"id": "a", "text": "fail"}); isErr || len(f.opened) != 1 {
		t.Errorf("append_note = %s, opened %v", text, f.opened)
	}
	if got := f.todos["a"].Notes; got != "Tests still fail\n\nfail" {
		t.Errorf("notes = %q", got)
	}
}

func TestListTags(t *testing.T) {
	text, isErr := call(t, connect(t, newFake()), "list_tags", nil)
	if isErr || !strings.Contains(text, `"name":"Ready"`) || !strings.Contains(text, `"id":"tag-Ready"`) {
		t.Errorf("list_tags = %s", text)
	}
}

func TestScheduleTodo(t *testing.T) {
	due := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen, Start: "anytime", DueDate: &due})
	cs := connect(t, f)
	text, isErr := call(t, cs, "schedule_todo", map[string]any{"id": "a", "when": "2026-12-03@09:30"})
	if isErr || f.todos["a"].Reminder != "09:30" || !strings.Contains(text, "when: 2026-12-03") {
		t.Errorf("date@reminder: %s", text)
	}
	if text, isErr := call(t, cs, "schedule_todo", map[string]any{"id": "a", "when": "someday"}); isErr || f.todos["a"].Start != "someday" {
		t.Errorf("someday: %s", text)
	}
	text, isErr = call(t, cs, "schedule_todo", map[string]any{"id": "a", "deadline": ""})
	if isErr || f.todos["a"].DueDate != nil || !strings.HasSuffix(f.opened[len(f.opened)-1], "deadline=&id=a") {
		t.Errorf("clear deadline: %s %v", text, f.opened)
	}
	f.ignore = true
	if text, isErr := call(t, cs, "schedule_todo", map[string]any{"id": "a", "when": "2026-12-09"}); !isErr || !strings.Contains(text, "repeating") {
		t.Errorf("unapplied: %s", text)
	}
}

func TestMoveTodo(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen, Start: "anytime", ProjectID: "p1", ProjectName: "Work", HeadingID: "h", HeadingName: "H"})
	cs := connect(t, f)
	if text, isErr := call(t, cs, "move_todo", map[string]any{"id": "a", "to": "Inbox"}); isErr || f.todos["a"].ProjectID != "" || f.todos["a"].HeadingID != "" {
		t.Errorf("to Inbox: %s", text)
	}
	if !strings.Contains(f.opened[0], "TMInboxListSource") {
		t.Errorf("script = %v", f.opened)
	}
	text, isErr := call(t, cs, "move_todo", map[string]any{"id": "a", "to": "Work", "heading": "Later"})
	if isErr || !strings.Contains(f.opened[1], "list-id=p1") || f.todos["a"].HeadingName != "Later" {
		t.Errorf("to project: %s %v", text, f.opened)
	}
	if text, isErr := call(t, cs, "move_todo", map[string]any{"id": "a", "to": "Nowhere"}); !isErr {
		t.Errorf("unknown list: %s", text)
	}
}

func TestCancelTodo(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen})
	if text, isErr := call(t, connect(t, f), "cancel_todo", map[string]any{"id": "a"}); isErr || f.todos["a"].Status != things.StatusCanceled {
		t.Errorf("cancel: %s", text)
	}
}

func TestChangeTags(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "A", Status: things.StatusOpen, TagNames: "Ready,Work"})
	cs := connect(t, f)
	text, isErr := call(t, cs, "change_tags", map[string]any{"id": "a", "add": []string{"Working"}, "remove": []string{"Ready"}})
	if isErr || len(f.opened) != 1 || f.todos["a"].TagNames != "Work,Working" {
		t.Errorf("change_tags: %s, opened %v, tags %q", text, f.opened, f.todos["a"].TagNames)
	}
	text, isErr = call(t, cs, "change_tags", map[string]any{"id": "a", "add": []string{"Nope"}, "remove": []string{"Work"}})
	if !isErr || len(f.opened) != 1 || f.todos["a"].TagNames != "Work,Working" {
		t.Errorf("unknown tag: %s, opened %v", text, f.opened)
	}
}

func TestGetProject(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "Tile the floor", Status: things.StatusOpen})
	text, isErr := call(t, connect(t, f), "get_project", map[string]any{"id": "Work"})
	p, _ := f.ProjectPage("Work")
	if isErr || text != things.ProjectToMarkdown(p) || !strings.Contains(text, "- [ ] Tile the floor") || !strings.Contains(text, "## Later") {
		t.Errorf("get_project = %s", text)
	}
	if _, isErr := call(t, connect(t, f), "get_project", map[string]any{"id": "Nope"}); !isErr {
		t.Error("unknown project should fail")
	}
}

func TestCreateProject(t *testing.T) {
	f := newFake()
	doc := "---\ntags: Work\n---\n\n# Q2 Planning\n\nNotes.\n\n## Research\n\n- [ ] Market analysis\n  Look at three.\n"
	text, isErr := call(t, connect(t, f), "create_project", map[string]any{"markdown": doc})
	if isErr || !strings.Contains(text, "# Q2 Planning") || !strings.Contains(text, "## Research") || !strings.Contains(text, "- [ ] Market analysis") {
		t.Errorf("create_project = %s", text)
	}
	if !strings.Contains(f.opened[0], "things:///json?data=") || strings.Contains(f.opened[0], "auth-token") {
		t.Errorf("opened %v", f.opened)
	}
	if text, isErr := call(t, connect(t, f), "create_project", map[string]any{"markdown": "---\narea: Nowhere\n---\n\n# X\n"}); !isErr {
		t.Errorf("unknown area: %s", text)
	}
}

func TestFind(t *testing.T) {
	f := newFake(things.Todo{ID: "a", Name: "Visit the Café", Status: things.StatusOpen})
	text, isErr := call(t, connect(t, f), "find", map[string]any{"query": "cafe"})
	if isErr || !strings.Contains(text, `"id":"a"`) || !strings.Contains(text, `"lists":[]`) || !strings.Contains(text, `"logbook":[]`) {
		t.Errorf("find = %s", text)
	}
}
