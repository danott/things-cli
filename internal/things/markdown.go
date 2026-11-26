package things

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ParsedChecklistItem holds a checklist item with its completion state as
// parsed from markdown. Used when the JSON command is needed to preserve
// completion status on write.
type ParsedChecklistItem struct {
	Title  string
	Status Status // open, completed or canceled: `- [ ]`, `- [x]`, `- [-]`
}

// TodoToMarkdown renders a Todo as an editable markdown document.
func TodoToMarkdown(t *Todo) string {
	var b strings.Builder

	// Frontmatter — always emit all fields so the editor shows what's editable
	deadline := ""
	if t.DueDate != nil {
		deadline = t.DueDate.Format("2006-01-02")
	}
	fmt.Fprintf(&b, "---\nid: %s\nstatus: %s\nwhen: %s\ndeadline: %s\ntags: %s\nlist: %s\nheading: %s\n",
		t.ID, t.Status, WhenString(t), deadline, t.TagNames, todoListName(t), t.HeadingName)
	// Read-only lines, printed when set. The parsers skip keys they don't
	// know, so writing the document back ignores them. list-id and
	// heading-id are left out on purpose: they'd win over an edited name.
	readOnly := func(key, val string) {
		if val != "" {
			fmt.Fprintf(&b, "%s: %s\n", key, val)
		}
	}
	stamp := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format(time.RFC3339)
	}
	if t.Trashed {
		readOnly("trashed", "true")
	}
	readOnly("repeats", t.Repeats)
	readOnly("project-id", t.ProjectID)
	readOnly("area-id", t.AreaID)
	readOnly("created", stamp(t.CreationDate))
	readOnly("modified", stamp(t.ModificationDate))
	readOnly("completed", stamp(t.CompletionDate))
	readOnly("canceled", stamp(t.CancellationDate))
	b.WriteString("---\n\n")

	// Title as H1
	fmt.Fprintf(&b, "# %s\n", t.Name)

	// Notes, with task-list lines escaped so they stay notes
	if t.Notes != "" {
		fmt.Fprintf(&b, "\n%s\n", escapeTaskLines(t.Notes))
	}

	// Checklist items: [ ] open, [x] completed, [-] canceled
	if len(t.ChecklistItems) > 0 {
		b.WriteString("\n")
		for _, item := range t.ChecklistItems {
			fmt.Fprintf(&b, "- [%s] %s\n", checkMark(item.Status), item.Name)
		}
	}

	return b.String()
}

// ProjectToMarkdown renders a project as its page in Things: frontmatter
// with the keys that have values, the notes, the open todos under their
// headings (empty headings too), and how many items are logged. Todos and
// headings come from ProjectPage.
func ProjectToMarkdown(p *Project) string {
	var b strings.Builder
	b.WriteString("---\n")
	line := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
	}
	day := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format("2006-01-02")
	}
	line("id", p.ID)
	line("status", string(p.Status))
	line("when", day(p.ActivationDate))
	line("deadline", day(p.DueDate))
	line("tags", p.TagNames)
	line("area", p.AreaName)
	if p.Trashed {
		line("trashed", "true")
	}
	if p.Progress != nil && p.Progress.Total > 0 {
		line("progress", fmt.Sprintf("%d/%d", p.Progress.Done, p.Progress.Total))
	}
	b.WriteString("---\n\n")
	fmt.Fprintf(&b, "# %s\n", p.Name)
	if p.Notes != "" {
		fmt.Fprintf(&b, "\n%s\n", p.Notes)
	}

	byHeading := map[string][]Todo{}
	for _, t := range p.Todos {
		byHeading[t.HeadingID] = append(byHeading[t.HeadingID], t)
	}
	items := func(todos []Todo) {
		if len(todos) == 0 {
			return
		}
		b.WriteString("\n")
		for _, t := range todos {
			fmt.Fprintf(&b, "- [ ] %s\n", t.Name)
		}
	}
	items(byHeading[""])
	for _, h := range p.Headings {
		fmt.Fprintf(&b, "\n## %s\n", h.Name)
		items(byHeading[h.ID])
	}
	if p.LoggedCount > 0 {
		noun := "items"
		if p.LoggedCount == 1 {
			noun = "item"
		}
		fmt.Fprintf(&b, "\n%d logged %s\n", p.LoggedCount, noun)
	}
	return b.String()
}

// todoListName is the project or area a todo belongs to, as `list:` shows it.
func todoListName(t *Todo) string {
	if t.ProjectName != "" {
		return t.ProjectName
	}
	return t.AreaName
}

// BlankTodoMarkdown returns a template for creating a new todo in the editor,
// with title pre-filled (it may be empty).
func BlankTodoMarkdown(title string) string {
	return "---\nstatus: open\nwhen: \ndeadline: \ntags: \nlist: \nheading: \n---\n\n# " + title + "\n"
}

// OmitUnchangedTodoFields clears fields in opts that would restate the
// current todo's value but still have a side effect in Things, so writing
// back an unedited document never changes anything:
//
//   - when: any explicit `when` counts as a reschedule, which resets the
//     todo's position in Today.
//   - list/list-id/heading/heading-id: sending the todo's own project can
//     take it out of its heading. Placement is sent only when the list or
//     heading differs from where the todo is now, and then all of it is
//     sent so Things resolves the heading within the target project.
func OmitUnchangedTodoFields(opts *UpdateTodoOptions, current *Todo) {
	if opts.When != "" && (opts.When == WhenString(current) ||
		(current.ActivationDate != nil && opts.When == current.ActivationDate.Format("2006-01-02"))) {
		opts.When = ""
	}

	sameList := (opts.List == "" && opts.ListID == "") ||
		(opts.ListID == "" && opts.List == todoListName(current)) ||
		(opts.ListID != "" && (opts.ListID == current.ProjectID || (current.ProjectID == "" && opts.ListID == current.AreaID)))
	var sameHeading bool
	if opts.HeadingID != "" {
		sameHeading = opts.HeadingID == current.HeadingID
	} else {
		sameHeading = opts.Heading == current.HeadingName
	}
	if sameList && sameHeading {
		opts.List, opts.ListID, opts.Heading, opts.HeadingID = "", "", "", ""
	}
}

// ParseTodoMarkdown parses an editor markdown document into a title and fields.
// It returns the title and the notes/checklist/metadata extracted from the document.
// ParseTodoMarkdown reads a document for a new todo. A create honours
// status and completion-date in the frontmatter and ticked checklist items;
// items keeps each item's state for CreateTodo.
func ParseTodoMarkdown(src string) (title string, opts AddTodoOptions, items []ParsedChecklistItem, err error) {
	fm, body := SplitFrontmatter(src)
	if fm != "" {
		if err := parseFrontmatterIntoAdd(fm, &opts); err != nil {
			return "", opts, nil, err
		}
	}
	title, notes, items := parseBody(body)
	opts.Notes = notes
	opts.ChecklistItems = ChecklistItemsString(items)
	return title, opts, items, nil
}

// AddFromMarkdown reads a document for a new todo and returns its title and
// the URL that creates it. It requires a title.
func AddFromMarkdown(src string) (title string, opts AddTodoOptions, items []ParsedChecklistItem, b *URLBuilder, err error) {
	title, opts, items, err = ParseTodoMarkdown(src)
	if err != nil {
		return "", opts, nil, nil, err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return "", opts, nil, nil, fmt.Errorf("the document needs a title: a line starting with \"# \"")
	}
	b, err = CreateTodo(title, opts, items)
	return title, opts, items, b, err
}

// DocumentID is the id: in a document's frontmatter, or "".
func DocumentID(src string) string {
	fm, _ := SplitFrontmatter(src)
	for _, line := range strings.Split(fm, "\n") {
		if key, val, ok := parseFrontmatterLine(line); ok && key == "id" {
			return val
		}
	}
	return ""
}

// CreateTodo returns the URL that creates a todo: the add URL, or a JSON
// create when the todo is finished or has ticked checklist items, which the
// add URL can't express. items may be nil when opts.ChecklistItems is used.
func CreateTodo(title string, opts AddTodoOptions, items []ParsedChecklistItem) (*URLBuilder, error) {
	finished := opts.Status != nil && *opts.Status != StatusOpen
	ticked := false
	for _, it := range items {
		ticked = ticked || it.Status != StatusOpen && it.Status != ""
	}
	if !finished && !ticked {
		return AddTodo(title, opts), nil
	}
	payload, err := BuildTodoCreateJSON(title, opts, items)
	if err != nil {
		return nil, err
	}
	return JSONCommand(payload, "", opts.Reveal), nil
}

// BuildTodoCreateJSON is a things:///json create for one todo. It needs no
// auth token. The completion date must carry a zone: one without makes
// Things drop the whole payload silently.
func BuildTodoCreateJSON(title string, opts AddTodoOptions, items []ParsedChecklistItem) (string, error) {
	type itemAttrs struct {
		Title     string `json:"title"`
		Completed bool   `json:"completed,omitempty"`
		Canceled  bool   `json:"canceled,omitempty"`
	}
	type item struct {
		Type       string    `json:"type"`
		Attributes itemAttrs `json:"attributes"`
	}
	type attrs struct {
		Title          string   `json:"title"`
		Notes          string   `json:"notes,omitempty"`
		When           string   `json:"when,omitempty"`
		Deadline       string   `json:"deadline,omitempty"`
		Tags           []string `json:"tags,omitempty"`
		List           string   `json:"list,omitempty"`
		ListID         string   `json:"list-id,omitempty"`
		Heading        string   `json:"heading,omitempty"`
		HeadingID      string   `json:"heading-id,omitempty"`
		Completed      bool     `json:"completed,omitempty"`
		Canceled       bool     `json:"canceled,omitempty"`
		CompletionDate string   `json:"completion-date,omitempty"`
		ChecklistItems []item   `json:"checklist-items,omitempty"`
	}
	a := attrs{
		Title: title, Notes: opts.Notes, When: opts.When, Deadline: opts.Deadline,
		List: opts.List, ListID: opts.ListID, Heading: opts.Heading, HeadingID: opts.HeadingID,
		CompletionDate: opts.CompletionDate,
	}
	if opts.Status != nil {
		a.Completed = *opts.Status == StatusCompleted
		a.Canceled = *opts.Status == StatusCanceled
	}
	if !a.Completed && !a.Canceled {
		a.CompletionDate = ""
	}
	for _, t := range strings.Split(opts.Tags, ",") {
		if tag := strings.TrimSpace(t); tag != "" {
			a.Tags = append(a.Tags, tag)
		}
	}
	if items == nil {
		for _, t := range strings.Split(opts.ChecklistItems, "\n") {
			if t = strings.TrimSpace(t); t != "" {
				items = append(items, ParsedChecklistItem{Title: t, Status: StatusOpen})
			}
		}
	}
	for _, it := range items {
		a.ChecklistItems = append(a.ChecklistItems, item{Type: "checklist-item", Attributes: itemAttrs{
			Title: it.Title, Completed: it.Status == StatusCompleted, Canceled: it.Status == StatusCanceled}})
	}
	payload, err := json.Marshal([]struct {
		Type       string `json:"type"`
		Attributes attrs  `json:"attributes"`
	}{{Type: "to-do", Attributes: a}})
	return string(payload), err
}

// ParseTodoMarkdownForUpdate parses an editor markdown document into update options.
func ParseTodoMarkdownForUpdate(src string) (title string, opts UpdateTodoOptions, checklist []ParsedChecklistItem, err error) {
	fm, body := SplitFrontmatter(src)
	if fm != "" {
		if err := parseFrontmatterIntoUpdate(fm, &opts); err != nil {
			return "", opts, nil, err
		}
	}
	title, notes, checklist := parseBody(body)
	opts.Notes = notes
	opts.ChecklistItems = ChecklistItemsString(checklist)
	opts.Title = title
	return title, opts, checklist, nil
}

// SplitFrontmatter splits a document into frontmatter and body.
// Frontmatter is the content between the first two --- delimiters.
func SplitFrontmatter(src string) (frontmatter, body string) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	if strings.HasPrefix(src, "---\n---\n") {
		return "", src[8:]
	}
	if !strings.HasPrefix(src, "---\n") {
		return "", src
	}
	rest := src[4:] // skip opening ---\n
	end := strings.Index(rest, "\n---\n")
	if end == -1 {
		return "", src
	}
	return rest[:end], rest[end+5:] // skip \n---\n
}

func parseFrontmatterIntoAdd(fm string, opts *AddTodoOptions) error {
	completionDate := ""
	for _, line := range strings.Split(fm, "\n") {
		key, val, ok := parseFrontmatterLine(line)
		if !ok {
			continue
		}
		switch key {
		case "status":
			st, err := parseStatus(val)
			if err != nil {
				return err
			}
			if st != nil && *st != StatusOpen {
				opts.Status = st
			}
		case "completion-date":
			completionDate = strings.TrimSpace(val)
		case "when":
			opts.When = val
		case "deadline":
			opts.Deadline = val
		case "tags":
			opts.Tags = val
		case "list":
			opts.List = val
		case "list-id":
			opts.ListID = val
		case "heading":
			opts.Heading = val
		case "heading-id":
			opts.HeadingID = val
		}
	}
	if completionDate != "" {
		if opts.Status == nil {
			return fmt.Errorf("completion-date needs status: completed or canceled")
		}
		at, err := ParseCompletedAt(completionDate, time.Now())
		if err != nil {
			return err
		}
		opts.CompletionDate = CompletionDateParam(at)
	}
	return nil
}

func parseFrontmatterIntoUpdate(fm string, opts *UpdateTodoOptions) error {
	for _, line := range strings.Split(fm, "\n") {
		key, val, ok := parseFrontmatterLine(line)
		if !ok {
			continue
		}
		switch key {
		case "status":
			st, err := parseStatus(val)
			if err != nil {
				return err
			}
			opts.Status = st
		case "when":
			opts.When = val
		case "deadline":
			opts.Deadline = val
		case "tags":
			opts.Tags = val
		case "list":
			opts.List = val
		case "list-id":
			opts.ListID = val
		case "heading":
			opts.Heading = val
		case "heading-id":
			opts.HeadingID = val
		}
	}
	return nil
}

func parseFrontmatterLine(line string) (key, val string, ok bool) {
	i := strings.IndexByte(line, ':')
	if i == -1 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:i])
	val = strings.TrimSpace(line[i+1:])
	return key, val, key != ""
}

// ChecklistItemsString converts parsed checklist items to the newline-separated
// string expected by the URL scheme (completion state is discarded).
func ChecklistItemsString(items []ParsedChecklistItem) string {
	titles := make([]string, len(items))
	for i, item := range items {
		titles[i] = item.Title
	}
	return strings.Join(titles, "\n")
}

// parseBody extracts the title (H1), notes, and checklist items from the body.
// Checklist items are lines starting with "- [ ]" or "- [x]".
// Everything else (excluding the H1 line) is notes.
func parseBody(body string) (title, notes string, checklist []ParsedChecklistItem) {
	var noteLines []string
	found := false
	for _, line := range strings.Split(body, "\n") {
		if !found && (strings.HasPrefix(line, "# ") || line == "#") {
			title = strings.TrimPrefix(strings.TrimPrefix(line, "#"), " ")
			found = true
			continue
		}
		if m := checklistLine.FindStringSubmatch(line); m != nil {
			checklist = append(checklist, ParsedChecklistItem{Title: m[2], Status: markStatus(m[1])})
			continue
		}
		if escapedTaskLine.MatchString(line) {
			line = line[1:] // one level of escaping off
		}
		noteLines = append(noteLines, line)
	}
	notes = trimBlankLines(strings.Join(noteLines, "\n"))
	return title, notes, checklist
}

var (
	checklistLine   = regexp.MustCompile(`^- \[([ xX-])\] (.*)$`)
	taskLine        = regexp.MustCompile(`^\\*- \[[ xX-]\] `)
	escapedTaskLine = regexp.MustCompile(`^\\+- \[[ xX-]\] `)
)

// escapeTaskLines puts a backslash before notes lines that would parse as
// checklist items (or as already-escaped ones), so notes round-trip as
// notes. parseBody takes one backslash off.
func escapeTaskLines(notes string) string {
	lines := strings.Split(notes, "\n")
	for i, l := range lines {
		if taskLine.MatchString(l) {
			lines[i] = `\` + l
		}
	}
	return strings.Join(lines, "\n")
}

// trimBlankLines drops blank lines at the start and end, keeping the first
// line's indentation.
func trimBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func checkMark(s Status) string {
	switch s {
	case StatusCompleted:
		return "x"
	case StatusCanceled:
		return "-"
	}
	return " "
}

func markStatus(mark string) Status {
	switch mark {
	case "x", "X":
		return StatusCompleted
	case "-":
		return StatusCanceled
	}
	return StatusOpen
}

// parseStatus reads a status: value. Blank leaves the status alone (nil).
func parseStatus(val string) (*Status, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "":
		return nil, nil
	case "open":
		return StatusPtr(StatusOpen), nil
	case "completed":
		return StatusPtr(StatusCompleted), nil
	case "canceled", "cancelled":
		return StatusPtr(StatusCanceled), nil
	}
	return nil, fmt.Errorf("status %q must be open, completed or canceled", val)
}

// WhenString is a todo's when in Things' own words, as the document prints
// it: today or evening for an open todo dated today or earlier, the date for
// a later one, anytime or someday for one without a date, and blank for the
// Inbox and repeating templates. A finished todo shows its date, if any. A
// reminder follows as @HH:MM.
//
// Writing a document back: a when equal to this is unchanged, and sends
// nothing; a blank when on a dated todo moves it to Anytime.
func WhenString(t *Todo) string {
	if t.Repeats == "template" {
		// A template shows its next date, as Upcoming does.
		if t.ActivationDate == nil {
			return ""
		}
		return t.ActivationDate.Format("2006-01-02")
	}
	var when string
	switch {
	case t.ActivationDate != nil && t.Status == StatusOpen && !t.ActivationDate.After(today()):
		when = "today"
		if t.StartBucket == StartBucketEvening {
			when = "evening"
		}
	case t.ActivationDate != nil:
		when = t.ActivationDate.Format("2006-01-02")
	case t.Status != StatusOpen:
		return ""
	case t.Start == "anytime" || t.Start == "someday":
		return t.Start
	default:
		return ""
	}
	if t.Reminder != "" {
		when += "@" + t.Reminder
	}
	return when
}

func today() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}
