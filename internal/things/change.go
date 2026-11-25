package things

import (
	"encoding/json"
	"slices"
	"strings"
)

// TodoChange is what writing a todo document back changes: only the fields
// that differ from the todo as it is. Re-sending an unchanged status keeps
// the completion date but isn't free, and re-sending a checklist replaces
// every item (new ids, ticked ones re-dated), so leaving them out matters.
type TodoChange struct {
	ID        string
	Title     *string
	Notes     *string
	Tags      []string // nil: unchanged
	Status    *Status
	When      string // a date, a when word, or "anytime" to clear the date
	Deadline  string // a date; see ClearDeadline
	Checklist []ParsedChecklistItem
	// ChecklistChanged sends Checklist whole: Things can't change one item.
	ChecklistChanged bool
	// ClearDeadline removes the deadline, which only the update URL can do.
	ClearDeadline                    bool
	List, ListID, Heading, HeadingID string
}

// Empty reports whether the document changes nothing.
func (c TodoChange) Empty() bool {
	payload, _ := c.JSON()
	return payload == "" && !c.ClearDeadline
}

// DiffTodo reads a todo document and returns what it changes on current.
// Frontmatter keys the document leaves out leave their fields alone. A blank
// deadline: clears the deadline, and a blank when: moves a dated todo to
// Anytime (a Someday todo shows a blank when: too, so it sends nothing).
func DiffTodo(current *Todo, src string) (TodoChange, string, error) {
	title, opts, checklist, err := ParseTodoMarkdownForUpdate(src)
	if err != nil {
		return TodoChange{}, "", err
	}
	keys := frontmatterKeys(src)
	c := TodoChange{ID: current.ID}

	if title != current.Name {
		c.Title = &title
	}
	if strings.TrimSpace(opts.Notes) != strings.TrimSpace(current.Notes) {
		c.Notes = &opts.Notes
	}
	if keys["tags"] {
		want, have := splitList(opts.Tags), splitList(current.TagNames)
		if !sameSet(want, have) {
			c.Tags = want
			if c.Tags == nil {
				c.Tags = []string{}
			}
		}
	}
	if keys["status"] && opts.Status != nil && *opts.Status != current.Status {
		c.Status = opts.Status
	}
	if keys["deadline"] {
		have := ""
		if current.DueDate != nil {
			have = current.DueDate.Format("2006-01-02")
		}
		switch {
		case opts.Deadline == "" && have != "":
			c.ClearDeadline = true
		case opts.Deadline != "" && opts.Deadline != have:
			c.Deadline = opts.Deadline
		}
	}

	// when and placement: an unchanged when or list still reschedules or
	// moves the todo, so OmitUnchangedTodoFields drops them.
	blankWhen := keys["when"] && opts.When == ""
	OmitUnchangedTodoFields(&opts, current)
	switch {
	case blankWhen && current.ActivationDate != nil:
		c.When = "anytime"
	case opts.When != "":
		c.When = opts.When
	}
	c.List, c.ListID, c.Heading, c.HeadingID = opts.List, opts.ListID, opts.Heading, opts.HeadingID

	if !sameChecklist(checklist, current.ChecklistItems) {
		c.Checklist, c.ChecklistChanged = checklist, true
	}
	return c, title, nil
}

// JSON is the things:///json update for the change, or "" when only
// ClearDeadline (or nothing) is left.
func (c TodoChange) JSON() (string, error) {
	attrs := map[string]any{}
	set := func(k string, v any) { attrs[k] = v }
	if c.Title != nil {
		set("title", *c.Title)
	}
	if c.Notes != nil {
		set("notes", *c.Notes)
	}
	if c.Tags != nil {
		set("tags", c.Tags)
	}
	if c.Status != nil {
		switch *c.Status {
		case StatusCompleted:
			set("completed", true)
		case StatusCanceled:
			set("canceled", true)
		case StatusOpen:
			set("completed", false)
		}
	}
	for k, v := range map[string]string{"when": c.When, "deadline": c.Deadline, "list": c.List,
		"list-id": c.ListID, "heading": c.Heading, "heading-id": c.HeadingID} {
		if v != "" {
			set(k, v)
		}
	}
	if c.ChecklistChanged {
		items := []map[string]any{}
		for _, it := range c.Checklist {
			a := map[string]any{"title": it.Title}
			switch it.Status {
			case StatusCompleted:
				a["completed"] = true
			case StatusCanceled:
				a["canceled"] = true
			}
			items = append(items, map[string]any{"type": "checklist-item", "attributes": a})
		}
		set("checklist-items", items)
	}
	if len(attrs) == 0 {
		return "", nil
	}
	b, err := json.Marshal([]map[string]any{{"type": "to-do", "operation": "update", "id": c.ID, "attributes": attrs}})
	return string(b), err
}

// URLs are what to open, in order: the JSON update, then the deadline clear.
func (c TodoChange) URLs(authToken string) ([]*URLBuilder, error) {
	var urls []*URLBuilder
	payload, err := c.JSON()
	if err != nil {
		return nil, err
	}
	if payload != "" {
		urls = append(urls, JSONCommand(payload, authToken, false))
	}
	if c.ClearDeadline {
		urls = append(urls, NewURL("update").Set("id", c.ID).Set("auth-token", authToken).Clear("deadline"))
	}
	return urls, nil
}

// Applied reports whether t shows every field the change sent.
func (c TodoChange) Applied(t *Todo) bool {
	if c.Title != nil && t.Name != strings.TrimSpace(*c.Title) {
		return false
	}
	if c.Notes != nil && strings.TrimSpace(t.Notes) != strings.TrimSpace(*c.Notes) {
		return false
	}
	if c.Tags != nil && !sameSet(c.Tags, splitList(t.TagNames)) {
		return false
	}
	if c.Status != nil && t.Status != *c.Status {
		return false
	}
	if c.ChecklistChanged && !sameChecklist(c.Checklist, t.ChecklistItems) {
		return false
	}
	if c.ClearDeadline && t.DueDate != nil {
		return false
	}
	if c.Deadline != "" && (t.DueDate == nil || t.DueDate.Format("2006-01-02") != c.Deadline) {
		return false
	}
	if c.When == "anytime" && t.ActivationDate != nil {
		return false
	}
	if isDate(c.When) && (t.ActivationDate == nil || t.ActivationDate.Format("2006-01-02") != c.When) {
		return false
	}
	return true
}

func isDate(s string) bool {
	return len(s) == 10 && s[4] == '-' && s[7] == '-'
}

func frontmatterKeys(src string) map[string]bool {
	fm, _ := SplitFrontmatter(src)
	keys := map[string]bool{}
	for _, line := range strings.Split(fm, "\n") {
		if k, _, ok := parseFrontmatterLine(line); ok {
			keys[k] = true
		}
	}
	return keys
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func sameChecklist(want []ParsedChecklistItem, have []ChecklistItem) bool {
	if len(want) != len(have) {
		return false
	}
	for i, w := range want {
		st := w.Status
		if st == "" {
			st = StatusOpen
		}
		if strings.TrimSpace(w.Title) != strings.TrimSpace(have[i].Name) || st != have[i].Status {
			return false
		}
	}
	return true
}
