package things

import (
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Find works like Things' Quick Find (checked against the iOS app): lists,
// areas, projects and tags first, then to-dos, open or finished but not yet
// logged, repeat templates included, each matched anywhere in its name.
// Headings never match. With deep it does what Continue Search does: to-dos
// also match by notes or checklist, and a Logbook group adds logged items,
// newest first. Matching ignores case and accents ("cafe" finds "Café").

// FindList is a built-in list, such as Today.
type FindList struct {
	ID   string `json:"id"` // the CLI view name
	Name string `json:"name"`
}

// FindTodo is a to-do Find matched, and what matched: name, notes or
// checklist.
type FindTodo struct {
	Todo
	Matched string `json:"matched"`
}

// FindResult is every group, each an array even when empty.
type FindResult struct {
	Lists    []FindList `json:"lists"`
	Areas    []Area     `json:"areas"`
	Projects []Project  `json:"projects"`
	Tags     []Tag      `json:"tags"`
	Todos    []FindTodo `json:"todos"`
	Logbook  []FindTodo `json:"logbook"`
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

// Find searches by name, and with deep, notes, checklists and the Logbook.
func (d *DB) Find(query string, deep bool) (FindResult, error) {
	r := FindResult{Lists: []FindList{}, Areas: []Area{}, Projects: []Project{}, Tags: []Tag{}, Todos: []FindTodo{}, Logbook: []FindTodo{}}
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

	var checklists map[string][]ChecklistItem
	if deep {
		if checklists, err = d.checklistItemsByTask(); err != nil {
			return r, err
		}
	}
	matched := func(t Todo) string {
		switch {
		case Matches(query, t.Name):
			return "name"
		case !deep:
			return ""
		case Matches(query, t.Notes):
			return "notes"
		}
		for _, it := range checklists[t.ID] {
			if Matches(query, it.Name) {
				return "checklist"
			}
		}
		return ""
	}

	// Open to-dos, then those finished since Things last logged, with
	// repeat templates last, as Quick Find and Search list them.
	rows, err := d.db.Query(todosQuery + ` AND (t.status = 0 OR (t.status IN (2, 3) AND t.stopDate >
		(SELECT manualLogDate FROM TMSettings LIMIT 1))) GROUP BY t.uuid
		ORDER BY t.status <> 0, t.rt1_recurrenceRule IS NOT NULL, t."index"`)
	if err != nil {
		return r, err
	}
	live, err := d.scanTodos(rows)
	rows.Close()
	if err != nil {
		return r, err
	}
	for _, t := range live {
		if m := matched(t); m != "" {
			r.Todos = append(r.Todos, FindTodo{Todo: t, Matched: m})
		}
	}
	if !deep {
		return r, nil
	}
	cutoff, err := d.logCutoff()
	if err != nil {
		return r, err
	}
	cutoff = cutoff.Add(time.Millisecond) // Until is exclusive; logged means at or before
	logged, err := d.ListLogbook(LogbookOptions{Limit: -1, Until: &cutoff})
	if err != nil {
		return r, err
	}
	for _, t := range logged {
		if m := matched(t); m != "" {
			r.Logbook = append(r.Logbook, FindTodo{Todo: t, Matched: m})
		}
	}
	return r, nil
}
