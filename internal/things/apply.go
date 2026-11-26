package things

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Waiting for writes
//
// The URL scheme and AppleScript give no answer, and Things drops parts of a
// write it can't apply (an unknown tag, a heading the project lacks) without
// a word. Applier opens a write, then reads the database until every field
// the write asked for shows, and otherwise names the ones that didn't.

// Check is one field a write asked for.
type Check struct {
	Field string
	Want  string
	Has   func(*Todo) string
	OK    func(*Todo) bool
}

// ApplyStore is what Applier reads.
type ApplyStore interface {
	GetTodo(titleOrID string) (*Todo, error)
	TodosTitled(title string) ([]Todo, error)
}

// Applier opens writes and waits for Things to apply them.
type Applier struct {
	Store    ApplyStore
	Timeout  time.Duration
	Interval time.Duration
}

// ErrNotApplied is wrapped by the error for a write that didn't show in time.
var ErrNotApplied = errors.New("Things didn't apply")

// Update runs write (opening URLs or a script) for todo id, then waits until
// every check holds. When only the heading is missing it answers with the
// todo and a note, since Things ignores a heading the project doesn't have.
func (a Applier) Update(ctx context.Context, id string, write func() error, checks []Check) (*Todo, string, error) {
	if err := write(); err != nil {
		return nil, "", err
	}
	deadline := time.Now().Add(a.Timeout)
	for {
		t, err := a.Store.GetTodo(id)
		if err != nil {
			return nil, "", err
		}
		unmet := Unmet(t, checks)
		if len(unmet) == 0 {
			return t, "", nil
		}
		if time.Now().After(deadline) {
			if onlyHeading(unmet) {
				return t, fmt.Sprintf("Note: Things didn't put it under the heading %q; the project may not have it.", unmet[0].Want), nil
			}
			return t, "", unmetError(t, unmet)
		}
		if err := sleepCtx(ctx, a.Interval); err != nil {
			return nil, "", err
		}
	}
}

// Create runs write, then waits for a todo titled title that wasn't there
// before, and for checks on it.
func (a Applier) Create(ctx context.Context, title string, write func() error, checks []Check) (*Todo, string, error) {
	before, err := a.Store.TodosTitled(title)
	if err != nil {
		return nil, "", err
	}
	known := map[string]bool{}
	for _, t := range before {
		known[t.ID] = true
	}
	if err := write(); err != nil {
		return nil, "", err
	}
	deadline := time.Now().Add(a.Timeout)
	for {
		now, err := a.Store.TodosTitled(title)
		if err != nil {
			return nil, "", err
		}
		for _, t := range now {
			if !known[t.ID] {
				return a.Update(ctx, t.ID, func() error { return nil }, checks)
			}
		}
		if time.Now().After(deadline) {
			return nil, "", fmt.Errorf("%w the create: no new todo titled %q showed up in time; check Things before trying again, or you may make a duplicate", ErrNotApplied, title)
		}
		if err := sleepCtx(ctx, a.Interval); err != nil {
			return nil, "", err
		}
	}
}

// Unmet returns the checks t doesn't pass.
func Unmet(t *Todo, checks []Check) []Check {
	var out []Check
	for _, c := range checks {
		if !c.OK(t) {
			out = append(out, c)
		}
	}
	return out
}

func onlyHeading(unmet []Check) bool {
	for _, c := range unmet {
		if c.Field != "heading" && c.Field != "heading-id" {
			return false
		}
	}
	return len(unmet) > 0
}

func unmetError(t *Todo, unmet []Check) error {
	var parts []string
	for _, c := range unmet {
		has := ""
		if c.Has != nil {
			has = c.Has(t)
		}
		parts = append(parts, fmt.Sprintf("%s (asked %s, has %s)", c.Field, quoteOrNone(c.Want), quoteOrNone(has)))
	}
	return fmt.Errorf("%w: %s", ErrNotApplied, strings.Join(parts, "; "))
}

func quoteOrNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func day(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Local().Format("2006-01-02")
}

// Checks for each field.

func checkEq(field, want string, has func(*Todo) string) Check {
	return Check{Field: field, Want: want, Has: has, OK: func(t *Todo) bool { return has(t) == want }}
}

func TitleCheck(title string) Check {
	return checkEq("title", strings.TrimSpace(title), func(t *Todo) string { return strings.TrimSpace(t.Name) })
}

func NotesCheck(notes string) Check {
	return checkEq("notes", strings.TrimSpace(notes), func(t *Todo) string { return strings.TrimSpace(t.Notes) })
}

// AppendedNotesCheck holds once the notes end with text, as its own line.
func AppendedNotesCheck(text string) Check {
	text = strings.TrimSpace(text)
	return Check{Field: "notes", Want: "… " + text, Has: func(t *Todo) string { return t.Notes },
		OK: func(t *Todo) bool {
			n := strings.TrimSpace(t.Notes)
			return n == text || strings.HasSuffix(n, "\n"+text)
		}}
}

func StatusCheck(s Status) Check {
	return checkEq("status", string(s), func(t *Todo) string { return string(t.Status) })
}

func CompletionDayCheck(at time.Time) Check {
	want := at.Local().Format("2006-01-02")
	return checkEq("completion date", want, func(t *Todo) string {
		if t.Status == StatusCanceled {
			return day(t.CancellationDate)
		}
		return day(t.CompletionDate)
	})
}

func DeadlineCheck(deadline string) Check {
	return checkEq("deadline", deadline, func(t *Todo) string { return day(t.DueDate) })
}

// WhenCheck checks a when value as the URL scheme takes it. anytime and
// someday only check the date is gone: the start (Anytime or Someday)
// isn't read.
func WhenCheck(when string, now time.Time) (Check, bool) {
	when, _, _ = strings.Cut(when, "@") // a reminder time isn't read
	today := now.Format("2006-01-02")
	has := func(t *Todo) string { return day(t.ActivationDate) }
	switch when {
	case "":
		return Check{}, false
	case "today":
		return checkEq("when", today, has), true
	case "evening":
		return Check{Field: "when", Want: "evening", Has: has, OK: func(t *Todo) bool {
			return has(t) == today && t.StartBucket == StartBucketEvening
		}}, true
	case "tomorrow":
		return checkEq("when", now.AddDate(0, 0, 1).Format("2006-01-02"), has), true
	case "anytime", "someday":
		return checkEq("when", "", has), true
	}
	if isDate(when) {
		return checkEq("when", when, has), true
	}
	return Check{}, false
}

func TagsCheck(tags []string) Check {
	want := strings.Join(tags, ", ")
	return Check{Field: "tags", Want: want, Has: func(t *Todo) string { return t.TagNames },
		OK: func(t *Todo) bool { return sameSet(tags, splitList(t.TagNames)) }}
}

func AddedTagsCheck(tags []string) Check {
	return Check{Field: "tags", Want: "+" + strings.Join(tags, ", "), Has: func(t *Todo) string { return t.TagNames },
		OK: func(t *Todo) bool {
			have := splitList(t.TagNames)
			for _, tag := range tags {
				if !slices.Contains(have, tag) {
					return false
				}
			}
			return true
		}}
}

func ListCheck(list string) Check {
	return Check{Field: "list", Want: list, Has: todoListName,
		OK: func(t *Todo) bool { return t.ProjectName == list || (t.ProjectName == "" && t.AreaName == list) }}
}

func ListIDCheck(id string) Check {
	return Check{Field: "list-id", Want: id, Has: func(t *Todo) string { return t.ProjectID + t.AreaID },
		OK: func(t *Todo) bool { return t.ProjectID == id || (t.ProjectID == "" && t.AreaID == id) }}
}

func HeadingCheck(name string) Check {
	return checkEq("heading", name, func(t *Todo) string { return t.HeadingName })
}

func HeadingIDCheck(id string) Check {
	return checkEq("heading-id", id, func(t *Todo) string { return t.HeadingID })
}

func ChecklistCheck(items []ParsedChecklistItem) Check {
	var names []string
	for _, it := range items {
		names = append(names, "["+checkMark(orOpen(it.Status))+"] "+it.Title)
	}
	return Check{Field: "checklist", Want: strings.Join(names, ", "), Has: func(t *Todo) string {
		var have []string
		for _, it := range t.ChecklistItems {
			have = append(have, "["+checkMark(it.Status)+"] "+it.Name)
		}
		return strings.Join(have, ", ")
	}, OK: func(t *Todo) bool { return sameChecklist(items, t.ChecklistItems) }}
}

func orOpen(s Status) Status {
	if s == "" {
		return StatusOpen
	}
	return s
}

// UpdateChecks are the checks for an update sent with these options.
func UpdateChecks(o UpdateTodoOptions, now time.Time) []Check {
	var cs []Check
	if o.Title != "" {
		cs = append(cs, TitleCheck(o.Title))
	}
	if o.Notes != "" {
		cs = append(cs, NotesCheck(o.Notes))
	}
	if o.AppendNotes != "" {
		cs = append(cs, AppendedNotesCheck(o.AppendNotes))
	}
	if o.PrependNotes != "" {
		p := strings.TrimSpace(o.PrependNotes)
		cs = append(cs, Check{Field: "notes", Want: p + " …", Has: func(t *Todo) string { return t.Notes },
			OK: func(t *Todo) bool { return strings.HasPrefix(strings.TrimSpace(t.Notes), p) }})
	}
	if c, ok := WhenCheck(o.When, now); ok {
		cs = append(cs, c)
	}
	if o.Deadline != "" {
		cs = append(cs, DeadlineCheck(o.Deadline))
	}
	if o.Tags != "" {
		cs = append(cs, TagsCheck(splitList(o.Tags)))
	}
	if o.AddTags != "" {
		cs = append(cs, AddedTagsCheck(splitList(o.AddTags)))
	}
	if o.ChecklistItems != "" {
		var items []ParsedChecklistItem
		for _, l := range strings.Split(o.ChecklistItems, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				items = append(items, ParsedChecklistItem{Title: l, Status: StatusOpen})
			}
		}
		cs = append(cs, ChecklistCheck(items))
	}
	if o.List != "" {
		cs = append(cs, ListCheck(o.List))
	}
	if o.ListID != "" {
		cs = append(cs, ListIDCheck(o.ListID))
	}
	if o.Heading != "" {
		cs = append(cs, HeadingCheck(o.Heading))
	}
	if o.HeadingID != "" {
		cs = append(cs, HeadingIDCheck(o.HeadingID))
	}
	if o.Status != nil {
		cs = append(cs, StatusCheck(*o.Status))
	}
	if at, err := time.Parse(time.RFC3339, o.CompletionDate); err == nil {
		cs = append(cs, CompletionDayCheck(at))
	}
	return cs
}

// AddChecks are the checks for a new todo made with these options.
func AddChecks(o AddTodoOptions, items []ParsedChecklistItem, now time.Time) []Check {
	u := UpdateTodoOptions{Notes: o.Notes, When: o.When, Deadline: o.Deadline, Tags: o.Tags, List: o.List,
		ListID: o.ListID, Heading: o.Heading, HeadingID: o.HeadingID, CompletionDate: o.CompletionDate}
	if items == nil {
		u.ChecklistItems = o.ChecklistItems
	}
	if o.Status != nil && *o.Status != StatusOpen {
		u.Status = o.Status
	}
	cs := UpdateChecks(u, now)
	if items != nil {
		cs = append(cs, ChecklistCheck(items))
	}
	return cs
}

// Checks are the checks for everything the change sends.
func (c TodoChange) Checks(now time.Time) []Check {
	var cs []Check
	if c.Title != nil {
		cs = append(cs, TitleCheck(*c.Title))
	}
	if c.Notes != nil {
		cs = append(cs, NotesCheck(*c.Notes))
	}
	if c.Tags != nil {
		cs = append(cs, TagsCheck(c.Tags))
	}
	if c.Status != nil {
		cs = append(cs, StatusCheck(*c.Status))
	}
	if c.ChecklistChanged {
		cs = append(cs, ChecklistCheck(c.Checklist))
	}
	if c.ClearDeadline {
		cs = append(cs, DeadlineCheck(""))
	} else if c.Deadline != "" {
		cs = append(cs, DeadlineCheck(c.Deadline))
	}
	if w, ok := WhenCheck(c.When, now); ok {
		cs = append(cs, w)
	}
	for _, p := range []struct {
		v string
		f func(string) Check
	}{{c.List, ListCheck}, {c.ListID, ListIDCheck}, {c.Heading, HeadingCheck}, {c.HeadingID, HeadingIDCheck}} {
		if p.v != "" {
			cs = append(cs, p.f(p.v))
		}
	}
	return cs
}

// NameStore lists what a write may name.
type NameStore interface {
	ListTags() ([]Tag, error)
	ListProjects() ([]Project, error)
	ListAreas() ([]Area, error)
}

// CheckNames fails before a write that names a tag, project or area Things
// doesn't have: Things would drop the tag, or file the todo in the Inbox,
// without saying so. list may be "".
func CheckNames(s NameStore, tags []string, list string) error {
	if len(tags) > 0 {
		all, err := s.ListTags()
		if err != nil {
			return err
		}
		var names []string
		for _, t := range all {
			names = append(names, t.Name)
		}
		for _, t := range tags {
			if !slices.Contains(names, t) {
				return fmt.Errorf("Things has no tag %q, and a write only adds existing tags; tags: %s (create one with `things tag add`)", t, strings.Join(names, ", "))
			}
		}
	}
	if list != "" {
		projects, err := s.ListProjects()
		if err != nil {
			return err
		}
		areas, err := s.ListAreas()
		if err != nil {
			return err
		}
		var names []string
		for _, p := range projects {
			if p.Name == list || p.ID == list {
				return nil
			}
			names = append(names, p.Name)
		}
		for _, a := range areas {
			if a.Name == list || a.ID == list {
				return nil
			}
			names = append(names, a.Name)
		}
		return fmt.Errorf("Things has no open project or area named %q; lists: %s", list, strings.Join(names, ", "))
	}
	return nil
}

// ScheduleChecks check a when value as schedule_todo and `todo move` send
// it: with the start for anytime and someday, and the reminder after @.
func ScheduleChecks(when string, now time.Time) []Check {
	var cs []Check
	if c, ok := WhenCheck(when, now); ok {
		cs = append(cs, c)
	}
	base, reminder, _ := strings.Cut(when, "@")
	if base == "anytime" || base == "someday" {
		cs = append(cs, checkEq("start", base, func(t *Todo) string { return t.Start }))
	}
	if reminder != "" {
		cs = append(cs, checkEq("reminder", reminder, func(t *Todo) string { return t.Reminder }))
	}
	return cs
}

// InboxCheck holds once a todo is in the Inbox: no project, area or heading.
func InboxCheck() Check {
	return Check{Field: "list", Want: "Inbox", Has: func(t *Todo) string {
		if t.Start == "inbox" && todoListName(t) == "" {
			return "Inbox"
		}
		return todoListName(t)
	}, OK: func(t *Todo) bool {
		return t.Start == "inbox" && t.ProjectID == "" && t.AreaID == "" && t.HeadingID == ""
	}}
}
