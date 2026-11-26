package things

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// A project document is what `project show --md` prints and create_project
// takes:
//
//	---
//	area: Work
//	---
//
//	# Q2 Planning
//
//	Project notes.
//
//	## Research
//
//	- [ ] Market analysis
//	  Notes for this todo.
//	- [x] Competitor review
//
// The first `# ` line is the title; lines before the first heading or todo
// are notes. `## ` (or `### `) starts a heading; `- [ ]` is a todo under the
// latest heading, `- [x]` a completed one, `- [-]` a canceled one, and lines
// indented below it are its notes. Read-only lines `project show` prints
// (progress:, "N logged items") are skipped. Headings can only be made with
// a new project.

// ProjectDocument is a parsed project document.
type ProjectDocument struct {
	Title, Notes         string
	When, Deadline, Tags string
	Area, AreaID         string
	Items                []ProjectItem
}

// ProjectItem is a heading, or a todo under the latest heading.
type ProjectItem struct {
	Heading string // set for a heading
	Title   string // set for a todo
	Notes   string
	Status  Status
}

var (
	projectTodoLine = regexp.MustCompile(`^- \[([ xX-])\] (.*)$`)
	loggedLine      = regexp.MustCompile(`^\d+ logged items?$`)
)

// ParseProjectMarkdown reads a project document.
func ParseProjectMarkdown(src string) (ProjectDocument, error) {
	var d ProjectDocument
	fm, body := SplitFrontmatter(src)
	for _, line := range strings.Split(fm, "\n") {
		key, val, ok := parseFrontmatterLine(line)
		if !ok {
			continue
		}
		switch key {
		case "when":
			d.When = val
		case "deadline":
			d.Deadline = val
		case "tags":
			d.Tags = val
		case "area":
			d.Area = val
		case "area-id":
			d.AreaID = val
		}
	}
	var notes []string
	started, titled := false, false
	for _, line := range strings.Split(body, "\n") {
		switch {
		case !titled && strings.HasPrefix(line, "# "):
			d.Title, titled = strings.TrimSpace(line[2:]), true
		case strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### "):
			started = true
			d.Items = append(d.Items, ProjectItem{Heading: strings.TrimSpace(strings.TrimLeft(line, "# "))})
		case projectTodoLine.MatchString(line):
			started = true
			m := projectTodoLine.FindStringSubmatch(line)
			d.Items = append(d.Items, ProjectItem{Title: strings.TrimSpace(m[2]), Status: markStatus(m[1])})
		case started && (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")):
			last := &d.Items[len(d.Items)-1]
			if last.Title == "" {
				return d, fmt.Errorf("indented text under the heading %q: only a todo can have notes", last.Heading)
			}
			last.Notes = strings.TrimSpace(last.Notes + "\n" + strings.TrimSpace(line))
		case strings.TrimSpace(line) == "" || loggedLine.MatchString(strings.TrimSpace(line)):
		case started:
			return d, fmt.Errorf("%q is outside a todo or heading: indent a todo's notes by two spaces", line)
		default:
			notes = append(notes, line)
		}
	}
	d.Notes = trimBlankLines(strings.Join(notes, "\n"))
	if d.Title == "" {
		return d, fmt.Errorf("the document needs a title: a line starting with \"# \"")
	}
	return d, nil
}

// CreateJSON is the things:///json create for the project, headings and
// todos in document order. A create needs no auth token.
func (d ProjectDocument) CreateJSON() (string, error) {
	attrs := map[string]any{"title": d.Title}
	for k, v := range map[string]string{"notes": d.Notes, "when": d.When, "deadline": d.Deadline,
		"area": d.Area, "area-id": d.AreaID} {
		if v != "" {
			attrs[k] = v
		}
	}
	if tags := splitList(d.Tags); len(tags) > 0 {
		attrs["tags"] = tags
	}
	var items []map[string]any
	for _, it := range d.Items {
		if it.Heading != "" {
			items = append(items, map[string]any{"type": "heading", "attributes": map[string]any{"title": it.Heading}})
			continue
		}
		a := map[string]any{"title": it.Title}
		if it.Notes != "" {
			a["notes"] = it.Notes
		}
		switch it.Status {
		case StatusCompleted:
			a["completed"] = true
		case StatusCanceled:
			a["canceled"] = true
		}
		items = append(items, map[string]any{"type": "to-do", "attributes": a})
	}
	if len(items) > 0 {
		attrs["items"] = items
	}
	b, err := json.Marshal([]map[string]any{{"type": "project", "attributes": attrs}})
	return string(b), err
}
