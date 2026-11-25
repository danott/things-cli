// Package mcpserver is a Model Context Protocol server for Things 3, run by
// `things mcp` over stdio. It reads from the Things database and writes
// through the things:/// URL scheme, with the same Markdown todo document
// that `things todo show` prints and `things todo update --edit` reads.
//
// It never deletes or moves to the Trash, on purpose.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Store is the read side: the Things database, or a fake in tests.
type Store interface {
	ListProjects() ([]things.Project, error)
	ListAreas() ([]things.Area, error)
	ListTodos(view string) ([]things.Todo, error)
	ListTodosWithCompleted(view string) ([]things.Todo, error)
	ListProjectTodos(titleOrID string) ([]things.Todo, error)
	ListProjectTodosWithCompleted(titleOrID string) ([]things.Todo, error)
	ListAreaTodos(titleOrID string) ([]things.Todo, error)
	ListAreaTodosWithCompleted(titleOrID string) ([]things.Todo, error)
	ListTagTodos(titleOrID string) ([]things.Todo, error)
	ListTagTodosWithCompleted(titleOrID string) ([]things.Todo, error)
	GetTodo(titleOrID string) (*things.Todo, error)
	// GetProject, ResolveArea and ResolveTag fail on an unknown or
	// ambiguous name, so a typo isn't read as an empty list.
	GetProject(titleOrID string) (*things.Project, error)
	ResolveArea(titleOrID string) (*things.Area, error)
	ResolveTag(titleOrID string) (*things.Tag, error)
	NewestTodoTitled(title string, since time.Time) (*things.Todo, error)
	ListLogbook(opts things.LogbookOptions) ([]things.Todo, error)
}

// Options wires the server to Things. Open and AuthToken default to the real
// URL scheme and token lookup; Timeout and Interval to 5s and 50ms.
type Options struct {
	Store     Store
	Open      func(thingsURL string) error
	AuthToken func() (string, error)
	Version   string
	// How long to wait for Things to apply a write, and how often to look.
	Timeout  time.Duration
	Interval time.Duration
	// Now and FirstWeekday fix the clock and the week for logbook horizons;
	// they default to time.Now and the user's calendar.
	Now          func() time.Time
	FirstWeekday func() time.Weekday
}

type server struct {
	Options
}

const instructions = `Things 3, the user's task manager.

A todo is a Markdown document:

    ---
    id: <id>
    status: open | completed | canceled
    when: YYYY-MM-DD, today, evening, tomorrow, anytime or someday (blank: no start date)
    deadline: YYYY-MM-DD
    tags: Tag One, Tag Two
    list: <project or area name>
    heading: <heading within that project>
    project-id: <id>
    area-id: <id>
    start-bucket: evening
    created: <RFC 3339 time>
    modified: <RFC 3339 time>
    completed: <RFC 3339 time>
    canceled: <RFC 3339 time>
    ---

    # Title

    Notes, as Markdown.

    - [ ] An open checklist item
    - [x] A completed checklist item
    - [-] A canceled checklist item

A notes line that would read as a checklist item is escaped with a backslash,
as in \- [ ] not a checklist item.

The lines after heading are for reading, printed only when set, and ignored on
write; list-id and heading-id may replace list and heading. get_todo returns
one; write_todo takes one. To change a todo, get it, edit the
document, and write the whole thing back: it replaces the todo's title, notes,
tags and checklist, so anything you leave out is removed. Leave out id to
create a todo instead; a create honours status, completion-date (when it was
finished: YYYY-MM-DD, RFC3339 or yesterday) and ticked items, to log work done
without a todo. For small changes, append_note, add_tag, remove_tag and
complete_todo change one thing and keep the rest.

list_logbook returns what was finished over a horizon such as last-week or
2026-10, as Markdown with each item's notes: that is where how it went lives.

Every write waits until Things has applied it and answers with the todo as it
now is. Nothing here deletes a todo.`

// New returns the MCP server, ready to Run on a transport.
func New(o Options) *mcp.Server {
	if o.Open == nil {
		o.Open = things.OpenURL
	}
	if o.AuthToken == nil {
		o.AuthToken = func() (string, error) { return things.ResolveAuthToken("") }
	}
	if o.Timeout == 0 {
		o.Timeout = 5 * time.Second
	}
	if o.Interval == 0 {
		o.Interval = 50 * time.Millisecond
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.FirstWeekday == nil {
		o.FirstWeekday = things.FirstWeekday
	}
	s := &server{o}

	srv := mcp.NewServer(
		&mcp.Implementation{Name: "things", Title: "Things", Version: o.Version},
		&mcp.ServerOptions{Instructions: instructions},
	)

	read := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)}
	additive := &mcp.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: ptr(false)}
	replacing := &mcp.ToolAnnotations{DestructiveHint: ptr(true), OpenWorldHint: ptr(false)}
	idempotent := &mcp.ToolAnnotations{DestructiveHint: ptr(false), IdempotentHint: true, OpenWorldHint: ptr(false)}

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_projects",
		Description: "Every open Things project: id, name, area and tags.",
		Annotations: read,
	}, s.listProjects)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_areas",
		Description: "Every Things area: id and name.",
		Annotations: read,
	}, s.listAreas)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "list_todos",
		Description: "Todos in Things' order, as summaries (get_todo has the notes and checklist). " +
			"Give one of project, area or view; tag narrows them, or lists every todo with that tag on its own. " +
			"Open todos only, unless include_completed adds those completed or canceled since Things last moved them to the Logbook.",
		Annotations: read,
	}, s.listTodos)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "list_logbook",
		Description: "What was finished over a range of days, with how it went: the Logbook as Markdown, " +
			"the same as `things logbook --md` prints, with finished projects, notes and checklists. " +
			"Give a horizon (" + things.HorizonForms + "), or since and/or until; with neither it covers the last 7 days. " +
			"Long ranges are cut at whole days, newest first, and the answer says how to get the rest.",
		Annotations: read,
	}, s.listLogbook)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_todo",
		Description: "One todo as a Markdown document: frontmatter, title, notes and checklist.",
		Annotations: read,
	}, s.getTodo)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "write_todo",
		Description: "Writes a todo from a Markdown document, in the format get_todo returns. " +
			"With an id in the frontmatter it replaces that todo's title, notes, tags and checklist; without one it creates a todo " +
			"(in the Inbox unless list names a project or area). Answers with the todo as Things now has it.",
		Annotations: replacing,
	}, s.writeTodo)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "append_note",
		Description: "Adds text to the end of a todo's notes, after a blank line. Never replaces what's there.",
		Annotations: additive,
	}, s.appendNote)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "add_tag",
		Description: "Adds a tag to a todo, keeping its others. The tag must already exist in Things.",
		Annotations: idempotent,
	}, s.addTag)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "remove_tag",
		Description: "Removes a tag from a todo, keeping its others.",
		Annotations: idempotent,
	}, s.removeTag)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "complete_todo",
		Description: "Marks a todo completed, as ticking its checkbox does. note adds how it went to the notes as a " +
			"paragraph, and completed_at files it on the day it was really done, all in one write.",
		Annotations: idempotent,
	}, s.completeTodo)

	return srv
}

func ptr[T any](v T) *T { return &v }

// Summaries

type projectSummary struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Area string   `json:"area,omitempty"`
	Tags []string `json:"tags,omitempty"`
}

type todoSummary struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Tags     []string `json:"tags,omitempty"`
	Project  string   `json:"project,omitempty"`
	Area     string   `json:"area,omitempty"`
	Heading  string   `json:"heading,omitempty"`
	When     string   `json:"when,omitempty"`
	Deadline string   `json:"deadline,omitempty"`
}

func summarize(t things.Todo) todoSummary {
	s := todoSummary{
		ID: t.ID, Name: t.Name, Status: string(t.Status), Tags: splitTags(t.TagNames),
		Project: t.ProjectName, Area: t.AreaName, Heading: t.HeadingName,
	}
	if t.ActivationDate != nil {
		s.When = t.ActivationDate.Format("2006-01-02")
	}
	if t.DueDate != nil {
		s.Deadline = t.DueDate.Format("2006-01-02")
	}
	return s
}

// splitTags splits the database's and the frontmatter's comma-separated tags.
func splitTags(s string) []string {
	var tags []string
	for _, t := range strings.Split(s, ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

// Reads

type noInput struct{}

type projectsOut struct {
	Projects []projectSummary `json:"projects"`
}

func (s *server) listProjects(_ context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, projectsOut, error) {
	projects, err := s.Store.ListProjects()
	if err != nil {
		return nil, projectsOut{}, err
	}
	out := projectsOut{Projects: []projectSummary{}}
	for _, p := range projects {
		out.Projects = append(out.Projects, projectSummary{ID: p.ID, Name: p.Name, Area: p.AreaName, Tags: splitTags(p.TagNames)})
	}
	return nil, out, nil
}

type areasOut struct {
	Areas []things.Area `json:"areas"`
}

func (s *server) listAreas(_ context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, areasOut, error) {
	areas, err := s.Store.ListAreas()
	if err != nil {
		return nil, areasOut{}, err
	}
	if areas == nil {
		areas = []things.Area{}
	}
	return nil, areasOut{Areas: areas}, nil
}

var views = []string{"inbox", "today", "upcoming", "anytime", "someday"}

type listTodosIn struct {
	Project          string `json:"project,omitempty" jsonschema:"a project's exact name or id"`
	Area             string `json:"area,omitempty" jsonschema:"an area's exact name or id"`
	View             string `json:"view,omitempty" jsonschema:"one of inbox, today, upcoming, anytime, someday"`
	Tag              string `json:"tag,omitempty" jsonschema:"only todos with this tag, e.g. Ready"`
	IncludeCompleted bool   `json:"include_completed,omitempty" jsonschema:"also todos completed or canceled but not yet in the Logbook"`
}

type todosOut struct {
	Todos []todoSummary `json:"todos"`
}

func (s *server) listTodos(_ context.Context, _ *mcp.CallToolRequest, in listTodosIn) (*mcp.CallToolResult, todosOut, error) {
	given := 0
	for _, v := range []string{in.Project, in.Area, in.View} {
		if v != "" {
			given++
		}
	}
	if given > 1 {
		return nil, todosOut{}, errors.New("give one of project, area or view")
	}
	if given == 0 && in.Tag == "" {
		return nil, todosOut{}, errors.New("give a project, an area, a view or a tag")
	}

	var (
		todos []things.Todo
		err   error
	)
	if in.Tag != "" {
		tag, err := s.Store.ResolveTag(in.Tag)
		if err != nil {
			return nil, todosOut{}, err
		}
		in.Tag = tag.Name
	}
	if in.Project != "" {
		p, err := s.Store.GetProject(in.Project)
		if err != nil {
			return nil, todosOut{}, err
		}
		in.Project = p.ID
	}
	if in.Area != "" {
		a, err := s.Store.ResolveArea(in.Area)
		if err != nil {
			return nil, todosOut{}, err
		}
		in.Area = a.ID
	}
	pick := func(open, withCompleted func(string) ([]things.Todo, error), arg string) {
		if in.IncludeCompleted {
			todos, err = withCompleted(arg)
		} else {
			todos, err = open(arg)
		}
	}
	switch {
	case in.Project != "":
		pick(s.Store.ListProjectTodos, s.Store.ListProjectTodosWithCompleted, in.Project)
	case in.Area != "":
		pick(s.Store.ListAreaTodos, s.Store.ListAreaTodosWithCompleted, in.Area)
	case in.View != "":
		if !slices.Contains(views, in.View) {
			return nil, todosOut{}, fmt.Errorf("unknown view %q: use one of %s", in.View, strings.Join(views, ", "))
		}
		pick(s.Store.ListTodos, s.Store.ListTodosWithCompleted, in.View)
	default:
		pick(s.Store.ListTagTodos, s.Store.ListTagTodosWithCompleted, in.Tag)
	}
	if err != nil {
		return nil, todosOut{}, err
	}

	out := todosOut{Todos: []todoSummary{}}
	for _, t := range todos {
		if in.Tag != "" && !slices.Contains(splitTags(t.TagNames), in.Tag) {
			continue
		}
		out.Todos = append(out.Todos, summarize(t))
	}
	return nil, out, nil
}

// logbookBudget caps list_logbook's Markdown, in bytes: past about 50,000
// characters, clients such as Claude Code save a result to a file instead.
const logbookBudget = 40000

type listLogbookIn struct {
	Horizon      string `json:"horizon,omitempty" jsonschema:"e.g. last-week, this-month, 30d, 2026-10 or 2026-11-20"`
	Since        string `json:"since,omitempty" jsonschema:"first day, YYYY-MM-DD"`
	Until        string `json:"until,omitempty" jsonschema:"last day, YYYY-MM-DD"`
	IncludeNotes *bool  `json:"include_notes,omitempty" jsonschema:"include notes (default true); false fits more days"`
	Project      string `json:"project,omitempty" jsonschema:"only this project's todos and the project itself (name or id)"`
	Area         string `json:"area,omitempty" jsonschema:"only this area's todos and projects, its projects' todos included (name or id)"`
	Tag          string `json:"tag,omitempty" jsonschema:"only items with this tag (name or id)"`
	Status       string `json:"status,omitempty" jsonschema:"completed or canceled"`
}

func (s *server) listLogbook(_ context.Context, _ *mcp.CallToolRequest, in listLogbookIn) (*mcp.CallToolResult, any, error) {
	now := s.Now()
	week := s.FirstWeekday()
	if in.Horizon != "" && (in.Since != "" || in.Until != "") {
		return nil, nil, errors.New("give a horizon or since/until, not both")
	}
	var from, to *time.Time
	switch {
	case in.Horizon != "":
		start, end, _, err := things.ResolveHorizon(in.Horizon, now, week)
		if err != nil {
			return nil, nil, err
		}
		from, to = &start, &end
	case in.Since != "" || in.Until != "":
		var err error
		if from, to, err = things.ParseLogbookRange(in.Since, in.Until, now, week); err != nil {
			return nil, nil, err
		}
	default:
		start, end, _, _ := things.ResolveHorizon("7d", now, week)
		from, to = &start, &end
	}

	opts := things.LogbookOptions{Limit: -1, Since: from, Until: to}
	if in.Project != "" {
		p, err := s.Store.GetProject(in.Project)
		if err != nil {
			return nil, nil, err
		}
		opts.ProjectID = p.ID
	}
	if in.Area != "" {
		a, err := s.Store.ResolveArea(in.Area)
		if err != nil {
			return nil, nil, err
		}
		opts.AreaID = a.ID
	}
	if in.Tag != "" {
		t, err := s.Store.ResolveTag(in.Tag)
		if err != nil {
			return nil, nil, err
		}
		opts.TagID = t.ID
	}
	switch in.Status {
	case "":
	case "completed":
		opts.Status = things.StatusPtr(things.StatusCompleted)
	case "canceled", "cancelled":
		opts.Status = things.StatusPtr(things.StatusCanceled)
	default:
		return nil, nil, fmt.Errorf("status must be completed or canceled, not %q", in.Status)
	}
	todos, err := s.Store.ListLogbook(opts)
	if err != nil {
		return nil, nil, err
	}
	if in.IncludeNotes != nil && !*in.IncludeNotes {
		for i := range todos {
			todos[i].Notes = ""
		}
	}

	completed := 0
	for _, t := range todos {
		if t.Status == things.StatusCompleted {
			completed++
		}
	}
	span := "up to now"
	switch {
	case from != nil && to != nil:
		span = from.Format("2006-01-02") + " to " + things.LastDay(*to).Format("2006-01-02")
	case from != nil:
		span = "since " + from.Format("2006-01-02")
	case to != nil:
		span = "through " + things.LastDay(*to).Format("2006-01-02")
	}
	summary := fmt.Sprintf("%d finished (%d completed, %d canceled), %s", len(todos), completed, len(todos)-completed, span)
	if len(todos) == 0 {
		summary = "Nothing finished, " + span + "."
	}

	kept, note := fitLogbook(todos, logbookBudget)
	if note != "" {
		summary += "\n" + note
	}
	return &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.TextContent{Text: summary},
		&mcp.TextContent{Text: output.LogbookMarkdown(kept)},
	}}, nil, nil
}

// fitLogbook keeps whole days of todos (newest first) while their Markdown
// fits in budget bytes. The newest day always comes back whole. note says
// what was left out and how to ask for it.
func fitLogbook(todos []things.Todo, budget int) (kept []things.Todo, note string) {
	end := 0
	for end < len(todos) {
		day := output.LogbookDay(todos[end])
		next := end
		for next < len(todos) && output.LogbookDay(todos[next]) == day {
			next++
		}
		if end > 0 && len(output.LogbookMarkdown(todos[:next])) > budget {
			break
		}
		end = next
	}
	kept = todos[:end]
	if size := len(output.LogbookMarkdown(kept)); end > 0 && size > budget {
		note = fmt.Sprintf("%s alone is %d bytes, over the %d-byte budget; it comes back whole.", output.LogbookDay(kept[0]), size, budget)
	}
	if end < len(todos) {
		oldestKept, _ := time.ParseInLocation("2006-01-02", output.LogbookDay(kept[end-1]), time.Local)
		dropped := fmt.Sprintf("Days before %s left out: call again with until: %s, or include_notes: false.",
			oldestKept.Format("2006-01-02"), oldestKept.AddDate(0, 0, -1).Format("2006-01-02"))
		note = strings.TrimSpace(note + " " + dropped)
	}
	return kept, note
}

type idInput struct {
	ID string `json:"id" jsonschema:"the todo's id"`
}

func (s *server) getTodo(_ context.Context, _ *mcp.CallToolRequest, in idInput) (*mcp.CallToolResult, any, error) {
	t, err := s.Store.GetTodo(in.ID)
	if err != nil {
		return nil, nil, err
	}
	return document(t, ""), nil, nil
}

// document answers with a todo's Markdown, after an optional note.
func document(t *things.Todo, note string) *mcp.CallToolResult {
	text := things.TodoToMarkdown(t)
	if note != "" {
		text = note + "\n\n" + text
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// Writes

type writeTodoIn struct {
	Markdown string `json:"markdown" jsonschema:"the whole todo as a Markdown document, in get_todo's format"`
}

func (s *server) writeTodo(ctx context.Context, _ *mcp.CallToolRequest, in writeTodoIn) (*mcp.CallToolResult, any, error) {
	src := in.Markdown // SplitFrontmatter takes care of CRLF
	if id := frontmatterID(src); id != "" {
		return s.updateTodo(ctx, id, src)
	}
	return s.createTodo(ctx, src)
}

// frontmatterID is the document's id, or "" for a new todo.
func frontmatterID(src string) string {
	fm, _ := things.SplitFrontmatter(src)
	for _, line := range strings.Split(fm, "\n") {
		if key, val, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(key) == "id" {
			return strings.TrimSpace(val)
		}
	}
	return ""
}

func (s *server) updateTodo(ctx context.Context, id, src string) (*mcp.CallToolResult, any, error) {
	current, err := s.Store.GetTodo(id)
	if err != nil {
		return nil, nil, err
	}
	title, opts, checklist, err := things.ParseTodoMarkdownForUpdate(src)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(title) == "" {
		return nil, nil, errors.New("the document needs a title: a line starting with \"# \"")
	}
	// An unedited when, list or heading would still reschedule or move it.
	things.OmitUnchangedTodoFields(&opts, current)
	payload, err := things.BuildTodoUpdateJSON(current.ID, opts, checklist)
	if err != nil {
		return nil, nil, err
	}
	token, err := s.AuthToken()
	if err != nil {
		return nil, nil, err
	}
	if err := s.Open(things.JSONCommand(payload, token, false).Build()); err != nil {
		return nil, nil, err
	}
	t, err := s.waitFor(ctx, current.ID, func(t *things.Todo) bool {
		return matches(t, title, opts, checklist)
	})
	if err != nil {
		return nil, nil, err
	}
	if t == nil {
		return nil, nil, errors.New("Things didn't apply the change in time; get_todo shows what it has")
	}
	return document(t, ""), nil, nil
}

// matches reports whether a todo has what a document asked for.
func matches(t *things.Todo, title string, opts things.UpdateTodoOptions, checklist []things.ParsedChecklistItem) bool {
	if t.Name != strings.TrimSpace(title) || strings.TrimSpace(t.Notes) != strings.TrimSpace(opts.Notes) {
		return false
	}
	if opts.Status != nil && t.Status != *opts.Status {
		return false
	}
	have, want := splitTags(t.TagNames), splitTags(opts.Tags)
	slices.Sort(have)
	slices.Sort(want)
	if !slices.Equal(have, want) || len(t.ChecklistItems) != len(checklist) {
		return false
	}
	for i, item := range checklist {
		got := t.ChecklistItems[i]
		if got.Name != item.Title || got.Status != item.Status {
			return false
		}
	}
	return true
}

func (s *server) createTodo(ctx context.Context, src string) (*mcp.CallToolResult, any, error) {
	title, opts, items, err := things.ParseTodoMarkdown(src)
	if err != nil {
		return nil, nil, err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, nil, errors.New("the document needs a title: a line starting with \"# \"")
	}
	// Creation dates are whole-ish seconds; allow for rounding.
	since := time.Now().Add(-2 * time.Second)
	b, err := things.CreateTodo(title, opts, items)
	if err != nil {
		return nil, nil, err
	}
	if err := s.Open(b.Build()); err != nil {
		return nil, nil, err
	}

	var made *things.Todo
	for deadline := time.Now().Add(s.Timeout); made == nil; {
		if made, err = s.Store.NewestTodoTitled(title, since); err != nil {
			return nil, nil, err
		}
		if made == nil {
			if time.Now().After(deadline) {
				return nil, nil, errors.New("Things didn't create the todo in time; check the Inbox before trying again")
			}
			if err := sleep(ctx, s.Interval); err != nil {
				return nil, nil, err
			}
		}
	}
	// The checklist and the rest, as get_todo has them.
	t, err := s.Store.GetTodo(made.ID)
	if err != nil {
		return nil, nil, err
	}
	var notes []string
	if opts.List != "" && t.ProjectName != opts.List && t.AreaName != opts.List {
		notes = append(notes, fmt.Sprintf("Note: Things has no project or area named %q, so this todo is in the Inbox.", opts.List))
	}
	if want := things.StatusOpen; opts.Status != nil && *opts.Status != want && t.Status != *opts.Status {
		notes = append(notes, fmt.Sprintf("Note: the document asked for status %s, but Things created it %s.", *opts.Status, t.Status))
	}
	note := strings.Join(notes, "\n")
	return document(t, note), nil, nil
}

type appendNoteIn struct {
	ID   string `json:"id" jsonschema:"the todo's id"`
	Text string `json:"text" jsonschema:"what to add to the end of the notes"`
}

func (s *server) appendNote(ctx context.Context, _ *mcp.CallToolRequest, in appendNoteIn) (*mcp.CallToolResult, any, error) {
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return nil, nil, errors.New("nothing to append")
	}
	return s.update(ctx, in.ID, func(t *things.Todo) things.UpdateTodoOptions {
		_, appendValue := things.AppendedNotes(t.Notes, text)
		return things.UpdateTodoOptions{AppendNotes: appendValue}
	}, func(t *things.Todo) bool {
		return strings.HasSuffix(strings.TrimSpace(t.Notes), text)
	}, "Things didn't add the note in time")
}

type tagIn struct {
	ID  string `json:"id" jsonschema:"the todo's id"`
	Tag string `json:"tag" jsonschema:"the tag's exact name"`
}

func (s *server) addTag(ctx context.Context, _ *mcp.CallToolRequest, in tagIn) (*mcp.CallToolResult, any, error) {
	tag := strings.TrimSpace(in.Tag)
	if tag == "" || strings.Contains(tag, ",") {
		return nil, nil, errors.New("give one tag name, without commas")
	}
	return s.update(ctx, in.ID, func(*things.Todo) things.UpdateTodoOptions {
		return things.UpdateTodoOptions{AddTags: tag}
	}, func(t *things.Todo) bool {
		return slices.Contains(splitTags(t.TagNames), tag)
	}, fmt.Sprintf("Things didn't add the tag %q: it adds only tags that already exist", tag))
}

func (s *server) removeTag(ctx context.Context, _ *mcp.CallToolRequest, in tagIn) (*mcp.CallToolResult, any, error) {
	tag := strings.TrimSpace(in.Tag)
	if tag == "" {
		return nil, nil, errors.New("give a tag name")
	}
	current, err := s.Store.GetTodo(in.ID)
	if err != nil {
		return nil, nil, err
	}
	tags := splitTags(current.TagNames)
	if !slices.Contains(tags, tag) {
		return document(current, fmt.Sprintf("Note: it didn't have the tag %q.", tag)), nil, nil
	}
	rest := slices.DeleteFunc(tags, func(t string) bool { return t == tag })
	// The URL scheme can't set tags to none, so this goes through the JSON
	// command, whose tags attribute replaces them all.
	if rest == nil {
		rest = []string{}
	}
	payload, err := json.Marshal([]map[string]any{{
		"type": "to-do", "operation": "update", "id": current.ID,
		"attributes": map[string]any{"tags": rest},
	}})
	if err != nil {
		return nil, nil, err
	}
	token, err := s.AuthToken()
	if err != nil {
		return nil, nil, err
	}
	if err := s.Open(things.JSONCommand(string(payload), token, false).Build()); err != nil {
		return nil, nil, err
	}
	t, err := s.waitFor(ctx, current.ID, func(t *things.Todo) bool {
		return !slices.Contains(splitTags(t.TagNames), tag)
	})
	if err != nil {
		return nil, nil, err
	}
	if t == nil {
		return nil, nil, errors.New("Things didn't remove the tag in time")
	}
	return document(t, ""), nil, nil
}

type completeTodoIn struct {
	ID          string `json:"id" jsonschema:"the todo's id"`
	Note        string `json:"note,omitempty" jsonschema:"how it went: added to the notes as a paragraph"`
	CompletedAt string `json:"completed_at,omitempty" jsonschema:"when it was finished, if not now: YYYY-MM-DD, YYYY-MM-DDTHH:MM, RFC3339 or yesterday, local time"`
}

func (s *server) completeTodo(ctx context.Context, _ *mcp.CallToolRequest, in completeTodoIn) (*mcp.CallToolResult, any, error) {
	note := strings.TrimSpace(in.Note)
	var at *time.Time
	if in.CompletedAt != "" {
		t, err := things.ParseCompletedAt(in.CompletedAt, s.Now())
		if err != nil {
			return nil, nil, err
		}
		at = &t
	}
	return s.update(ctx, in.ID, func(t *things.Todo) things.UpdateTodoOptions {
		o := things.UpdateTodoOptions{Status: things.StatusPtr(things.StatusCompleted)}
		if note != "" {
			_, o.AppendNotes = things.AppendedNotes(t.Notes, note)
		}
		if at != nil {
			o.CompletionDate = things.CompletionDateParam(*at)
		}
		return o
	}, func(t *things.Todo) bool {
		if t.Status != things.StatusCompleted {
			return false
		}
		if note != "" && !strings.HasSuffix(strings.TrimSpace(t.Notes), note) {
			return false
		}
		if at != nil && (t.CompletionDate == nil || t.CompletionDate.Local().Format("2006-01-02") != at.Local().Format("2006-01-02")) {
			return false
		}
		return true
	}, "Things didn't complete the todo in time (it can't complete or date a repeating todo this way)")
}

// update sends one things:///update for an existing todo and waits for done.
func (s *server) update(ctx context.Context, id string, change func(*things.Todo) things.UpdateTodoOptions, done func(*things.Todo) bool, failed string) (*mcp.CallToolResult, any, error) {
	current, err := s.Store.GetTodo(id)
	if err != nil {
		return nil, nil, err
	}
	if done(current) {
		return document(current, ""), nil, nil
	}
	token, err := s.AuthToken()
	if err != nil {
		return nil, nil, err
	}
	if err := s.Open(things.UpdateTodo(current.ID, token, change(current)).Build()); err != nil {
		return nil, nil, err
	}
	t, err := s.waitFor(ctx, current.ID, done)
	if err != nil {
		return nil, nil, err
	}
	if t == nil {
		return nil, nil, errors.New(failed)
	}
	return document(t, ""), nil, nil
}

// waitFor reads the todo until done says Things has applied a write. It
// answers nil, without an error, when that doesn't happen in time.
func (s *server) waitFor(ctx context.Context, id string, done func(*things.Todo) bool) (*things.Todo, error) {
	deadline := time.Now().Add(s.Timeout)
	for {
		t, err := s.Store.GetTodo(id)
		if err != nil {
			return nil, err
		}
		if done(t) {
			return t, nil
		}
		if time.Now().After(deadline) {
			return nil, nil
		}
		if err := sleep(ctx, s.Interval); err != nil {
			return nil, err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
