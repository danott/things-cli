package things

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Find works like Things' Quick Find: names first, grouped as Lists,
// Areas, Projects, Tags and To-Dos, each group in Things' own order. With
// deep it also does what Continue Search does: a last group, More, with
// to-dos and projects whose notes or checklist match, and finished ones.
// Matching ignores case and accents ("cafe" finds "Café").

// FindList is a built-in list, such as Today.
type FindList struct {
	ID   string `json:"id"` // the CLI view name
	Name string `json:"name"`
}

// FindMore is a deep match and what it matched: name, notes or checklist.
type FindMore struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    Status `json:"status"`
	IsProject bool   `json:"isProject,omitempty"`
	Matched   string `json:"matched"`
}

// FindResult is every group, each an array even when empty.
type FindResult struct {
	Lists    []FindList `json:"lists"`
	Areas    []Area     `json:"areas"`
	Projects []Project  `json:"projects"`
	Tags     []Tag      `json:"tags"`
	Todos    []Todo     `json:"todos"`
	More     []FindMore `json:"more"`
}

// FindLists are the built-in lists Quick Find offers, in sidebar order.
var FindLists = []FindList{
	{"inbox", "Inbox"}, {"today", "Today"}, {"upcoming", "Upcoming"}, {"anytime", "Anytime"},
	{"someday", "Someday"}, {"logbook", "Logbook"}, {"trash", "Trash"}, {"tomorrow", "Tomorrow"},
	{"deadlines", "Deadlines"}, {"repeating", "Repeating"},
}

// Fold lowercases s and removes its accents, for matching.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// Matches reports whether text contains query, ignoring case and accents.
func Matches(query, text string) bool {
	q := Fold(strings.TrimSpace(query))
	return q != "" && strings.Contains(Fold(text), q)
}

// Find searches by name, and with deep, notes, checklists and finished items.
func (d *DB) Find(query string, deep bool) (FindResult, error) {
	r := FindResult{Lists: []FindList{}, Areas: []Area{}, Projects: []Project{}, Tags: []Tag{}, Todos: []Todo{}, More: []FindMore{}}
	for _, l := range FindLists {
		if Matches(query, l.Name) {
			r.Lists = append(r.Lists, l)
		}
	}
	areas, err := d.ListAreas()
	if err != nil {
		return r, err
	}
	for _, a := range areas {
		if Matches(query, a.Name) {
			r.Areas = append(r.Areas, a)
		}
	}
	projects, err := d.ListProjects()
	if err != nil {
		return r, err
	}
	for _, p := range projects {
		if Matches(query, p.Name) {
			r.Projects = append(r.Projects, p)
		}
	}
	tags, err := d.ListTags()
	if err != nil {
		return r, err
	}
	for _, t := range tags {
		if Matches(query, t.Name) {
			r.Tags = append(r.Tags, t)
		}
	}
	rows, err := d.db.Query(todosQuery + ` AND t.status = 0 AND t.rt1_recurrenceRule IS NULL GROUP BY t.uuid ORDER BY t."index"`)
	if err != nil {
		return r, err
	}
	open, err := d.scanTodos(rows)
	rows.Close()
	if err != nil {
		return r, err
	}
	for _, t := range open {
		if Matches(query, t.Name) {
			r.Todos = append(r.Todos, t)
		}
	}
	if !deep {
		return r, nil
	}

	checklists, err := d.checklistItemsByTask()
	if err != nil {
		return r, err
	}
	matched := func(name, notes, id string) string {
		switch {
		case Matches(query, name):
			return "name"
		case Matches(query, notes):
			return "notes"
		}
		for _, it := range checklists[id] {
			if Matches(query, it.Name) {
				return "checklist"
			}
		}
		return ""
	}
	// Open to-dos and projects matching by notes or checklist.
	for _, t := range open {
		if m := matched(t.Name, t.Notes, t.ID); m != "" && m != "name" {
			r.More = append(r.More, FindMore{ID: t.ID, Name: t.Name, Status: t.Status, Matched: m})
		}
	}
	for _, p := range projects {
		if m := matched(p.Name, p.Notes, p.ID); m != "" && m != "name" {
			r.More = append(r.More, FindMore{ID: p.ID, Name: p.Name, Status: p.Status, IsProject: true, Matched: m})
		}
	}
	// Finished ones, newest first, as Continue Search adds the Logbook.
	logbook, err := d.ListLogbook(LogbookOptions{Limit: -1})
	if err != nil {
		return r, err
	}
	for _, t := range logbook {
		if m := matched(t.Name, t.Notes, t.ID); m != "" {
			r.More = append(r.More, FindMore{ID: t.ID, Name: t.Name, Status: t.Status, IsProject: t.IsProject, Matched: m})
		}
	}
	return r, nil
}
