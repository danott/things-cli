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
	Todos(q things.TodoQuery) ([]things.Todo, error)
	GetTodo(titleOrID string) (*things.Todo, error)
	// GetProject, ResolveArea and ResolveTag fail on an unknown or
	// ambiguous name, so a typo isn't read as an empty list.
	GetProject(titleOrID string) (*things.Project, error)
	ProjectPage(titleOrID string) (*things.Project, error)
	ProjectsTitled(title string) ([]string, error)
	ResolveArea(titleOrID string) (*things.Area, error)
	ResolveTag(titleOrID string) (*things.Tag, error)
	TodosTitled(title string) ([]things.Todo, error)
	ListTags() ([]things.Tag, error)
	Find(query string, deep bool) (things.FindResult, error)
	ListLogbook(opts things.LogbookOptions) ([]things.Todo, error)
}

// Options wires the server to Things. Open and AuthToken default to the real
// URL scheme and token lookup; Timeout and Interval to 5s and 50ms.
type Options struct {
	Store     Store
	Open      func(thingsURL string) error
	AuthToken func() (string, error)
	// RunScript runs AppleScript, for the one write the URL scheme lacks
	// (moving a todo to the Inbox). It defaults to osascript.
	RunScript func(things.AppleScript) error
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
    when: today, evening, tomorrow, anytime, someday or YYYY-MM-DD, @HH:MM for a reminder (blank: Inbox)
    deadline: YYYY-MM-DD (blank: none) (blank: none)
    tags: Tag One, Tag Two
    list: <project or area name>
    heading: <heading within that project>
    repeats: template or instance
    project-id: <id>
    area-id: <id>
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
write; list-id and heading-id may replace list and heading. Things won't
change when on a repeating todo. get_todo returns
one; write_todo takes one. To change a todo, get it, edit the document, and
write the whole thing back. Only what differs from the todo is sent, so an
unedited document changes nothing; notes or checklist lines you delete are
removed, and a frontmatter key you leave out leaves that field alone. A blank
deadline: clears the deadline, and a blank when: moves a dated todo to
Anytime. Editing any checklist item re-sends the whole checklist, which gives
every item a new id and re-dates the ticked ones. Leave out id to
create a todo instead; a create honours status, completion-date (when it was
finished: YYYY-MM-DD, RFC3339 or yesterday) and ticked items, to log work done
without a todo. For small changes, append_note, add_tag, remove_tag and
complete_todo change one thing and keep the rest, as do schedule_todo (when,
with @HH:MM for a reminder, and deadline), move_todo (Inbox, a project or an
area), cancel_todo and change_tags (add and remove tags in one write);
list_tags lists the tags that exist.

A project is a Markdown document too, as get_project returns it and
create_project takes it: frontmatter (when, deadline, tags, area), # title,
notes, then ## headings with - [ ] todos under them (indent a todo's notes by
two spaces). Headings can only be made with a new project.

list_logbook returns what was finished over a horizon such as last-week or
2026-10, as Markdown with each item's notes: that is where how it went lives.

Every write waits until Things shows every field it sent and answers with the
todo as it now is, or with an error naming each field Things didn't apply. A
tag, project or area that doesn't exist fails before anything is written. Nothing here deletes a todo.`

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
	if o.RunScript == nil {
		o.RunScript = func(s things.AppleScript) error { return s.Run() }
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
			"Open todos only, unless include_completed adds those completed or canceled since Things last moved them to the Logbook. " +
			"An area's list has the todos filed in it; list_projects has its projects.",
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
		Name: "get_project",
		Description: "One project as its page in Things, in Markdown: frontmatter with progress, notes, its open todos " +
			"under their headings (empty headings too), and how many items are logged. The same as `things project show`.",
		Annotations: read,
	}, s.getProject)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "create_project",
		Description: "Creates a project, with headings and todos, from a Markdown document in get_project's format: " +
			"frontmatter (when, deadline, tags, area), # title, notes, ## headings, and - [ ] todos with indented notes. " +
			"Headings can only be made this way, with a new project. Answers with the new project's page. It only adds.",
		Annotations: additive,
	}, s.createProject)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_todo",
		Description: "One todo as a Markdown document: frontmatter, title, notes and checklist.",
		Annotations: read,
	}, s.getTodo)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "write_todo",
		Description: "Writes a todo from a Markdown document, in the format get_todo returns. " +
			"With an id in the frontmatter it changes what differs from that todo (title, notes, tags, checklist, status, dates, placement); without one it creates a todo " +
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

	mcp.AddTool(srv, &mcp.Tool{
		Name: "find",
		Description: "Finds lists, areas, projects, tags and to-dos (open, or finished but not yet logged, repeating " +
			"ones included) by any part of their name, as Things' Quick Find does; case and accents don't matter. " +
			"deep does what Continue Search does: to-dos also match by notes or checklist, and a logbook group adds " +
			"logged items. Each to-do says what matched; every item has its id.",
		Annotations: read,
	}, s.find)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_tags",
		Description: "Every Things tag: id, name and parent. add_tag and change_tags only add tags listed here.",
		Annotations: read,
	}, s.listTags)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "schedule_todo",
		Description: "Changes when a todo starts and its deadline, leaving the rest. when is today, evening, tomorrow, " +
			"anytime, someday or YYYY-MM-DD, with @HH:MM for a reminder (2026-12-01@09:00); deadline is YYYY-MM-DD, " +
			"or \"\" to remove it. Things won't reschedule a repeating todo.",
		Annotations: idempotent,
	}, s.scheduleTodo)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "move_todo",
		Description: "Moves a todo to the Inbox, or to a project or area (name or id), optionally under a heading " +
			"of that project. Leaves the rest.",
		Annotations: idempotent,
	}, s.moveTodo)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "cancel_todo",
		Description: "Marks a todo canceled. Like completing it, the todo goes to the Logbook; nothing is deleted.",
		Annotations: idempotent,
	}, s.cancelTodo)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "change_tags",
		Description: "Adds and removes tags in one write, keeping the others: change_tags(id, add: [Working], remove: [Ready]). " +
			"Fails without writing if a tag to add doesn't exist (list_tags).",
		Annotations: idempotent,
	}, s.changeTags)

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
	s.When = things.WhenString(&t)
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

var views = []string{"inbox", "today", "upcoming", "anytime", "someday", "tomorrow", "deadlines", "repeating"}

type listTodosIn struct {
	Project          string `json:"project,omitempty" jsonschema:"a project's exact name or id"`
	Area             string `json:"area,omitempty" jsonschema:"an area's exact name or id"`
	View             string `json:"view,omitempty" jsonschema:"one of inbox, today, upcoming, anytime, someday, tomorrow, deadlines, repeating"`
	Tag              string `json:"tag,omitempty" jsonschema:"only todos with this tag, e.g. Ready"`
	IncludeCompleted bool   `json:"include_completed,omitempty" jsonschema:"also todos completed or canceled but not yet in the Logbook"`
}

type todosOut struct {
	Todos []todoSummary `json:"todos"`
}

func (s *server) listTodos(_ context.Context, _ *mcp.CallToolRequest, in listTodosIn) (*mcp.CallToolResult, todosOut, error) {
	if in.View != "" && !slices.Contains(views, in.View) {
		return nil, todosOut{}, fmt.Errorf("unknown view %q: use one of %s", in.View, strings.Join(views, ", "))
	}
	q := things.TodoQuery{View: in.View, IncludeCompleted: in.IncludeCompleted}
	if in.Tag != "" {
		tag, err := s.Store.ResolveTag(in.Tag)
		if err != nil {
			return nil, todosOut{}, err
		}
		q.TagID = tag.ID
	}
	if in.Project != "" {
		p, err := s.Store.GetProject(in.Project)
		if err != nil {
			return nil, todosOut{}, err
		}
		q.Project = p.ID
	}
	if in.Area != "" {
		a, err := s.Store.ResolveArea(in.Area)
		if err != nil {
			return nil, todosOut{}, err
		}
		q.Area = a.ID
	}
	if err := q.Validate(); err != nil {
		return nil, todosOut{}, err
	}
	todos, err := s.Store.Todos(q)
	if err != nil {
		return nil, todosOut{}, err
	}

	out := todosOut{Todos: []todoSummary{}}
	for _, t := range todos {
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
	if id := things.DocumentID(src); id != "" {
		return s.updateTodo(ctx, id, src)
	}
	return s.createTodo(ctx, src)
}

func (s *server) updateTodo(ctx context.Context, id, src string) (*mcp.CallToolResult, any, error) {
	current, err := s.Store.GetTodo(id)
	if err != nil {
		return nil, nil, err
	}
	change, title, err := things.DiffTodo(current, src)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(title) == "" {
		return nil, nil, errors.New("the document needs a title: a line starting with \"# \"")
	}
	// Only what differs is sent; an unedited document opens nothing.
	if change.Empty() {
		return document(current, ""), nil, nil
	}
	if err := things.CheckNames(s.Store, change.Tags, change.List); err != nil {
		return nil, nil, err
	}
	token, err := s.AuthToken()
	if err != nil {
		return nil, nil, err
	}
	urls, err := change.URLs(token)
	if err != nil {
		return nil, nil, err
	}
	return s.apply(ctx, current.ID, urls, change.Checks(s.Now()))
}

func (s *server) createTodo(ctx context.Context, src string) (*mcp.CallToolResult, any, error) {
	title, opts, items, b, err := things.AddFromMarkdown(src)
	if err != nil {
		return nil, nil, err
	}
	if err := things.CheckNames(s.Store, splitTags(opts.Tags), opts.List); err != nil {
		return nil, nil, err
	}
	t, note, err := s.applier().Create(ctx, title, s.opener(b), things.AddChecks(opts, items, s.Now()))
	if err != nil {
		return nil, nil, err
	}
	// The checklist and the rest, as get_todo has them.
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
	current, err := s.Store.GetTodo(in.ID)
	if err != nil {
		return nil, nil, err
	}
	_, appendValue := things.AppendedNotes(current.Notes, text)
	return s.update(ctx, current, things.UpdateTodoOptions{AppendNotes: appendValue}, things.AppendedNotesCheck(text))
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
	current, err := s.Store.GetTodo(in.ID)
	if err != nil {
		return nil, nil, err
	}
	if slices.Contains(splitTags(current.TagNames), tag) {
		return document(current, ""), nil, nil
	}
	if err := things.CheckNames(s.Store, []string{tag}, ""); err != nil {
		return nil, nil, err
	}
	return s.update(ctx, current, things.UpdateTodoOptions{AddTags: tag}, things.AddedTagsCheck([]string{tag}))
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
	return s.apply(ctx, current.ID, []*things.URLBuilder{things.JSONCommand(string(payload), token, false)},
		[]things.Check{things.TagsCheck(rest)})
}

type completeTodoIn struct {
	ID          string `json:"id" jsonschema:"the todo's id"`
	Note        string `json:"note,omitempty" jsonschema:"how it went: added to the notes as a paragraph"`
	CompletedAt string `json:"completed_at,omitempty" jsonschema:"when it was finished, if not now: YYYY-MM-DD, YYYY-MM-DDTHH:MM, RFC3339 or yesterday, local time"`
}

func (s *server) completeTodo(ctx context.Context, _ *mcp.CallToolRequest, in completeTodoIn) (*mcp.CallToolResult, any, error) {
	note := strings.TrimSpace(in.Note)
	o := things.UpdateTodoOptions{Status: things.StatusPtr(things.StatusCompleted)}
	if in.CompletedAt != "" {
		at, err := things.ParseCompletedAt(in.CompletedAt, s.Now())
		if err != nil {
			return nil, nil, err
		}
		o.CompletionDate = things.CompletionDateParam(at)
	}
	current, err := s.Store.GetTodo(in.ID)
	if err != nil {
		return nil, nil, err
	}
	if current.Status == things.StatusCompleted && note == "" && o.CompletionDate == "" {
		return document(current, ""), nil, nil
	}
	if note != "" {
		_, o.AppendNotes = things.AppendedNotes(current.Notes, note)
	}
	res, out, err := s.update(ctx, current, o, things.UpdateChecks(o, s.Now())...)
	if errors.Is(err, things.ErrNotApplied) {
		err = fmt.Errorf("%w (Things can't complete or date a repeating todo this way)", err)
	}
	return res, out, err
}

// update sends one things:///update for an existing todo and waits until
// every check holds.
func (s *server) update(ctx context.Context, current *things.Todo, o things.UpdateTodoOptions, checks ...things.Check) (*mcp.CallToolResult, any, error) {
	token, err := s.AuthToken()
	if err != nil {
		return nil, nil, err
	}
	return s.apply(ctx, current.ID, []*things.URLBuilder{things.UpdateTodo(current.ID, token, o)}, checks)
}

// apply opens urls in order and answers once Things shows every check, or
// with an error naming those it doesn't.
func (s *server) apply(ctx context.Context, id string, urls []*things.URLBuilder, checks []things.Check) (*mcp.CallToolResult, any, error) {
	t, note, err := s.applier().Update(ctx, id, s.opener(urls...), checks)
	if err != nil {
		return nil, nil, err
	}
	return document(t, note), nil, nil
}

func (s *server) applier() things.Applier {
	return things.Applier{Store: s.Store, Timeout: s.Timeout, Interval: s.Interval}
}

func (s *server) opener(urls ...*things.URLBuilder) func() error {
	return func() error {
		for _, u := range urls {
			if err := s.Open(u.Build()); err != nil {
				return err
			}
		}
		return nil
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

type tagsOut struct {
	Tags []tagSummary `json:"tags"`
}

type tagSummary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
}

func (s *server) listTags(_ context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, tagsOut, error) {
	tags, err := s.Store.ListTags()
	if err != nil {
		return nil, tagsOut{}, err
	}
	out := tagsOut{Tags: []tagSummary{}}
	for _, t := range tags {
		out.Tags = append(out.Tags, tagSummary{ID: t.ID, Name: t.Name, Parent: t.ParentTag})
	}
	return nil, out, nil
}

type scheduleIn struct {
	ID       string  `json:"id" jsonschema:"the todo's id"`
	When     *string `json:"when,omitempty" jsonschema:"today, evening, tomorrow, anytime, someday or YYYY-MM-DD, optionally @HH:MM for a reminder"`
	Deadline *string `json:"deadline,omitempty" jsonschema:"YYYY-MM-DD, or empty to remove the deadline"`
}

func (s *server) scheduleTodo(ctx context.Context, _ *mcp.CallToolRequest, in scheduleIn) (*mcp.CallToolResult, any, error) {
	if in.When == nil && in.Deadline == nil {
		return nil, nil, errors.New("give when, deadline or both")
	}
	current, err := s.Store.GetTodo(in.ID)
	if err != nil {
		return nil, nil, err
	}
	token, err := s.AuthToken()
	if err != nil {
		return nil, nil, err
	}
	var urls []*things.URLBuilder
	var checks []things.Check
	if in.When != nil && strings.TrimSpace(*in.When) != "" {
		when := strings.TrimSpace(*in.When)
		// JSON takes anytime, which the update URL doesn't.
		payload, err := json.Marshal([]map[string]any{{"type": "to-do", "operation": "update", "id": current.ID,
			"attributes": map[string]any{"when": when}}})
		if err != nil {
			return nil, nil, err
		}
		urls = append(urls, things.JSONCommand(string(payload), token, false))
		checks = append(checks, things.ScheduleChecks(when, s.Now())...)
	}
	if in.Deadline != nil {
		d := strings.TrimSpace(*in.Deadline)
		b := things.NewURL("update").Set("id", current.ID).Set("auth-token", token)
		if d == "" {
			b.Clear("deadline")
		} else {
			b.Set("deadline", d)
		}
		urls = append(urls, b)
		checks = append(checks, things.DeadlineCheck(d))
	}
	res, out, err := s.apply(ctx, current.ID, urls, checks)
	if errors.Is(err, things.ErrNotApplied) {
		err = fmt.Errorf("%w (Things won't reschedule a repeating todo)", err)
	}
	return res, out, err
}

type moveIn struct {
	ID      string `json:"id" jsonschema:"the todo's id"`
	To      string `json:"to" jsonschema:"Inbox, or a project or area's name or id"`
	Heading string `json:"heading,omitempty" jsonschema:"a heading in that project"`
}

func (s *server) moveTodo(ctx context.Context, _ *mcp.CallToolRequest, in moveIn) (*mcp.CallToolResult, any, error) {
	current, err := s.Store.GetTodo(in.ID)
	if err != nil {
		return nil, nil, err
	}
	to := strings.TrimSpace(in.To)
	if strings.EqualFold(to, "inbox") {
		if in.Heading != "" {
			return nil, nil, errors.New("the Inbox has no headings")
		}
		write := func() error { return s.RunScript(things.MoveTodoToInbox(current.ID)) }
		t, note, err := s.applier().Update(ctx, current.ID, write, []things.Check{things.InboxCheck()})
		if err != nil {
			return nil, nil, err
		}
		return document(t, note), nil, nil
	}
	listID, err := s.resolveList(to)
	if err != nil {
		return nil, nil, err
	}
	o := things.UpdateTodoOptions{ListID: listID, Heading: strings.TrimSpace(in.Heading)}
	return s.update(ctx, current, o, things.UpdateChecks(o, s.Now())...)
}

// resolveList returns the id of the project or area a name or id names.
func (s *server) resolveList(nameOrID string) (string, error) {
	if p, err := s.Store.GetProject(nameOrID); err == nil {
		return p.ID, nil
	}
	a, err := s.Store.ResolveArea(nameOrID)
	if err != nil {
		return "", fmt.Errorf("no project or area named %q", nameOrID)
	}
	return a.ID, nil
}

func (s *server) cancelTodo(ctx context.Context, _ *mcp.CallToolRequest, in idInput) (*mcp.CallToolResult, any, error) {
	current, err := s.Store.GetTodo(in.ID)
	if err != nil {
		return nil, nil, err
	}
	if current.Status == things.StatusCanceled {
		return document(current, ""), nil, nil
	}
	o := things.UpdateTodoOptions{Status: things.StatusPtr(things.StatusCanceled)}
	return s.update(ctx, current, o, things.StatusCheck(things.StatusCanceled))
}

type changeTagsIn struct {
	ID     string   `json:"id" jsonschema:"the todo's id"`
	Add    []string `json:"add,omitempty" jsonschema:"tags to add; each must exist"`
	Remove []string `json:"remove,omitempty" jsonschema:"tags to remove"`
}

func (s *server) changeTags(ctx context.Context, _ *mcp.CallToolRequest, in changeTagsIn) (*mcp.CallToolResult, any, error) {
	current, err := s.Store.GetTodo(in.ID)
	if err != nil {
		return nil, nil, err
	}
	var add []string
	for _, t := range in.Add {
		if t = strings.TrimSpace(t); t != "" {
			add = append(add, t)
		}
	}
	if err := things.CheckNames(s.Store, add, ""); err != nil {
		return nil, nil, err
	}
	tags := splitTags(current.TagNames)
	for _, r := range in.Remove {
		r = strings.TrimSpace(r)
		tags = slices.DeleteFunc(tags, func(t string) bool { return t == r })
	}
	for _, a := range add {
		if !slices.Contains(tags, a) {
			tags = append(tags, a)
		}
	}
	if tags == nil {
		tags = []string{}
	}
	if slices.Equal(tags, splitTags(current.TagNames)) {
		return document(current, ""), nil, nil
	}
	payload, err := json.Marshal([]map[string]any{{"type": "to-do", "operation": "update", "id": current.ID,
		"attributes": map[string]any{"tags": tags}}})
	if err != nil {
		return nil, nil, err
	}
	token, err := s.AuthToken()
	if err != nil {
		return nil, nil, err
	}
	return s.apply(ctx, current.ID, []*things.URLBuilder{things.JSONCommand(string(payload), token, false)},
		[]things.Check{things.TagsCheck(tags)})
}

func (s *server) getProject(_ context.Context, _ *mcp.CallToolRequest, in idInput) (*mcp.CallToolResult, any, error) {
	p, err := s.Store.ProjectPage(in.ID)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: things.ProjectToMarkdown(p)}}}, nil, nil
}

type createProjectIn struct {
	Markdown string `json:"markdown" jsonschema:"the project as a Markdown document, in get_project's format"`
}

func (s *server) createProject(ctx context.Context, _ *mcp.CallToolRequest, in createProjectIn) (*mcp.CallToolResult, any, error) {
	doc, err := things.ParseProjectMarkdown(in.Markdown)
	if err != nil {
		return nil, nil, err
	}
	if err := things.CheckNames(s.Store, splitTags(doc.Tags), doc.Area); err != nil {
		return nil, nil, err
	}
	payload, err := doc.CreateJSON()
	if err != nil {
		return nil, nil, err
	}
	before, err := s.Store.ProjectsTitled(doc.Title)
	if err != nil {
		return nil, nil, err
	}
	if err := s.Open(things.JSONCommand(payload, "", false).Build()); err != nil {
		return nil, nil, err
	}
	for deadline := time.Now().Add(s.Timeout); ; {
		ids, err := s.Store.ProjectsTitled(doc.Title)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range ids {
			if !slices.Contains(before, id) {
				p, err := s.Store.ProjectPage(id)
				if err != nil {
					return nil, nil, err
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: things.ProjectToMarkdown(p)}}}, nil, nil
			}
		}
		if time.Now().After(deadline) {
			return nil, nil, fmt.Errorf("Things didn't create the project %q in time; check Things before trying again", doc.Title)
		}
		if err := sleep(ctx, s.Interval); err != nil {
			return nil, nil, err
		}
	}
}

type findIn struct {
	Query string `json:"query" jsonschema:"part of a name, e.g. kitch for Kitchen Remodel"`
	Deep  bool   `json:"deep,omitempty" jsonschema:"also notes, checklists and the Logbook, like Continue Search"`
}

func (s *server) find(_ context.Context, _ *mcp.CallToolRequest, in findIn) (*mcp.CallToolResult, things.FindResult, error) {
	if strings.TrimSpace(in.Query) == "" {
		return nil, things.FindResult{}, errors.New("give a query")
	}
	r, err := s.Store.Find(in.Query, in.Deep)
	return nil, r, err
}
