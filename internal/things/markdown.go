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
	when := ""
	if t.ActivationDate != nil {
		when = t.ActivationDate.Format("2006-01-02")
	}
	deadline := ""
	if t.DueDate != nil {
		deadline = t.DueDate.Format("2006-01-02")
	}
	fmt.Fprintf(&b, "---\nid: %s\nstatus: %s\nwhen: %s\ndeadline: %s\ntags: %s\nlist: %s\nheading: %s\n",
		t.ID, t.Status, when, deadline, t.TagNames, todoListName(t), t.HeadingName)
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
	readOnly("project-id", t.ProjectID)
	readOnly("area-id", t.AreaID)
	if t.StartBucket == StartBucketEvening {
		readOnly("start-bucket", "evening")
	} else if t.StartBucket == StartBucketMorning && t.ActivationDate != nil {
		readOnly("start-bucket", "morning")
	}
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

// ProjectToMarkdown renders a Project as a markdown document with frontmatter,
// matching the format used by TodoToMarkdown.
func ProjectToMarkdown(p *Project) string {
	var b strings.Builder

	when := ""
	if p.ActivationDate != nil {
		when = p.ActivationDate.Format("2006-01-02")
	}
	deadline := ""
	if p.DueDate != nil {
		deadline = p.DueDate.Format("2006-01-02")
	}
	fmt.Fprintf(&b, "---\nid: %s\nstatus: %s\nwhen: %s\ndeadline: %s\ntags: %s\narea: %s\n---\n\n",
		p.ID, p.Status, when, deadline, p.TagNames, p.AreaName)

	fmt.Fprintf(&b, "# %s\n", p.Name)
	if p.Notes != "" {
		fmt.Fprintf(&b, "\n%s\n", p.Notes)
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
	if current.ActivationDate != nil && opts.When == current.ActivationDate.Format("2006-01-02") {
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

// ParsedChecklistItemsFromMarkdown returns structured checklist items parsed
// from a markdown document, preserving completion state.
func ParsedChecklistItemsFromMarkdown(src string) []ParsedChecklistItem {
	_, body := SplitFrontmatter(src)
	_, _, items := parseBody(body)
	return items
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

// BuildTodoUpdateJSON builds a Things JSON command payload for a full todo
// update, including all metadata fields and checklist items with per-item
// completion state. Use this instead of the URL scheme update when checklist
// completion state must be preserved.
//
// The document is the whole todo: notes, tags and checklist items are always
// sent, so leaving one empty clears it rather than keeping the old value.
func BuildTodoUpdateJSON(id string, opts UpdateTodoOptions, items []ParsedChecklistItem) (string, error) {
	type checklistItemAttrs struct {
		Title     string `json:"title"`
		Completed bool   `json:"completed,omitempty"`
		// Canceled wins over completed in Things' JSON.
		Canceled bool `json:"canceled,omitempty"`
	}
	type checklistItemObj struct {
		Type       string             `json:"type"`
		Attributes checklistItemAttrs `json:"attributes"`
	}
	type todoAttrs struct {
		Title          string             `json:"title,omitempty"`
		Notes          string             `json:"notes"`
		When           string             `json:"when,omitempty"`
		Deadline       string             `json:"deadline,omitempty"`
		Tags           []string           `json:"tags"`
		List           string             `json:"list,omitempty"`
		ListID         string             `json:"list-id,omitempty"`
		Heading        string             `json:"heading,omitempty"`
		HeadingID      string             `json:"heading-id,omitempty"`
		Completed      *bool              `json:"completed,omitempty"`
		Canceled       *bool              `json:"canceled,omitempty"`
		ChecklistItems []checklistItemObj `json:"checklist-items"`
	}
	type todoObj struct {
		Type       string    `json:"type"`
		Operation  string    `json:"operation"`
		ID         string    `json:"id"`
		Attributes todoAttrs `json:"attributes"`
	}

	attrs := todoAttrs{
		Title:     opts.Title,
		Notes:     opts.Notes,
		When:      opts.When,
		Deadline:  opts.Deadline,
		List:      opts.List,
		ListID:    opts.ListID,
		Heading:   opts.Heading,
		HeadingID: opts.HeadingID,
		// Empty, not nil, so they marshal as [] and clear the todo's.
		Tags:           []string{},
		ChecklistItems: []checklistItemObj{},
	}
	if opts.Status != nil {
		t, f := true, false
		switch *opts.Status {
		case StatusCompleted:
			attrs.Completed = &t
		case StatusCanceled:
			attrs.Canceled = &t
		case StatusOpen:
			attrs.Completed = &f
		}
	}

	for _, t := range strings.Split(opts.Tags, ",") {
		if tag := strings.TrimSpace(t); tag != "" {
			attrs.Tags = append(attrs.Tags, tag)
		}
	}

	for _, item := range items {
		attrs.ChecklistItems = append(attrs.ChecklistItems, checklistItemObj{
			Type:       "checklist-item",
			Attributes: checklistItemAttrs{Title: item.Title, Completed: item.Status == StatusCompleted, Canceled: item.Status == StatusCanceled},
		})
	}

	payload, err := json.Marshal([]todoObj{{
		Type:       "to-do",
		Operation:  "update",
		ID:         id,
		Attributes: attrs,
	}})
	if err != nil {
		return "", err
	}
	return string(payload), nil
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
