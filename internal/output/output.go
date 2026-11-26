package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/danott/things-cli/internal/things"
)

// ListOptions controls how a list of todos prints.
type ListOptions struct {
	Verbose bool // show ids
	// EveningHeader prints This Evening above the first evening todo. Only
	// the Today view sorts by bucket, so only it should set this.
	EveningHeader bool
	// ByDay puts a header over each day, as Upcoming shows it: Tomorrow,
	// the next days by weekday, then months and years; undated last.
	ByDay bool
	// Now is the day ByDay counts from; zero means today.
	Now time.Time
	// ByParent puts a header over each run of todos from one project or
	// area ("Area", "Project" or "Area › Project"), as Anytime, Someday
	// and a grouped Today show them. Loose todos get none.
	ByParent bool
	// subLevel is set inside a parent group, so headings drop a level.
	subLevel bool
}

// parentLabel names the project or area a todo sits in, or "".
func parentLabel(t things.Todo) string {
	switch {
	case t.AreaName != "" && t.ProjectName != "":
		return t.AreaName + " › " + t.ProjectName
	case t.ProjectName != "":
		return t.ProjectName
	}
	return t.AreaName
}

// printByParent prints runs of todos under their parent's header.
func printByParent(w io.Writer, todos []things.Todo, opts ListOptions, markdown bool) {
	inner := opts
	inner.ByParent, inner.EveningHeader, inner.subLevel = false, false, true
	var label string
	var run []things.Todo
	first := true
	flush := func() {
		if len(run) == 0 {
			return
		}
		switch {
		case label == "":
		case markdown:
			fmt.Fprintf(w, "\n### %s\n\n", label)
		default:
			if !first {
				fmt.Fprintln(w)
			}
			fmt.Fprintln(w, label)
			if run[0].HeadingID == "" {
				fmt.Fprintln(w) // a heading section brings its own blank line
			}
		}
		first = false
		if markdown {
			PrintTodosMarkdown(w, run, inner)
		} else {
			PrintTodosText(w, run, inner)
		}
	}
	for i, t := range todos {
		if l := parentLabel(t); i == 0 || l != label {
			flush()
			label, run = l, nil
		}
		run = append(run, t)
	}
	flush()
}

// dayHeader is the Upcoming header for a date: Tomorrow, "Mon 2026-11-30"
// within the week, the month's name this year, or the year.
func dayHeader(d *time.Time, now time.Time) string {
	if d == nil {
		return "Later"
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, now.Location())
	days := int(day.Sub(today).Hours()/24 + 0.5)
	switch {
	case days <= 0:
		return "Today"
	case days == 1:
		return "Tomorrow"
	case days < 7:
		return day.Format("Mon 2006-01-02")
	case day.Year() == today.Year():
		return day.Format("January")
	}
	return day.Format("2006")
}

func PrintTodosText(w io.Writer, todos []things.Todo, opts ListOptions) {
	if opts.ByParent {
		if opts.EveningHeader {
			printTodayByParent(w, todos, opts, false)
		} else {
			printByParent(w, todos, opts, false)
		}
		return
	}
	if opts.ByDay {
		printByDay(w, todos, opts, func(header string, group []things.Todo, first bool) {
			if !first {
				fmt.Fprintln(w)
			}
			fmt.Fprintf(w, "%s\n\n", header)
			inner := opts
			inner.ByDay = false
			PrintTodosText(w, group, inner)
		})
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	prevBucket := -1
	prevHeading := ""
	hasHeadings := false
	for _, t := range todos {
		if t.HeadingID != "" {
			hasHeadings = true
			break
		}
	}
	for _, t := range todos {
		if opts.EveningHeader && t.StartBucket == things.StartBucketEvening && prevBucket != things.StartBucketEvening {
			tw.Flush()
			fmt.Fprintf(w, "\nThis Evening\n\n")
			tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
			prevHeading = ""
		}
		prevBucket = t.StartBucket
		if hasHeadings && t.HeadingID != prevHeading {
			tw.Flush()
			if t.HeadingName != "" {
				fmt.Fprintf(w, "\n%s\n\n", t.HeadingName)
			} else {
				fmt.Fprintln(w)
			}
			tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
			prevHeading = t.HeadingID
		}
		check := "  "
		if t.Status == things.StatusCompleted {
			check = "x "
		} else if t.Status == things.StatusCanceled {
			check = "- "
		}
		name := t.Name
		if t.IsProject {
			name += " (project)"
		}
		if opts.Verbose {
			fmt.Fprintf(tw, "%s%s\t%s\n", check, name, t.ID)
		} else {
			fmt.Fprintf(tw, "%s%s\n", check, name)
		}
	}
	tw.Flush()
}

func PrintTodosMarkdown(w io.Writer, todos []things.Todo, opts ListOptions) {
	if opts.ByParent {
		if opts.EveningHeader {
			printTodayByParent(w, todos, opts, true)
		} else {
			printByParent(w, todos, opts, true)
		}
		return
	}
	if opts.ByDay {
		printByDay(w, todos, opts, func(header string, group []things.Todo, first bool) {
			if !first {
				fmt.Fprintln(w)
			}
			fmt.Fprintf(w, "## %s\n\n", header)
			inner := opts
			inner.ByDay = false
			PrintTodosMarkdown(w, group, inner)
		})
		return
	}
	prevBucket := -1
	prevHeading := ""
	hasHeadings := false
	for _, t := range todos {
		if t.HeadingID != "" {
			hasHeadings = true
			break
		}
	}
	for _, t := range todos {
		if opts.EveningHeader && t.StartBucket == things.StartBucketEvening && prevBucket != things.StartBucketEvening {
			fmt.Fprintf(w, "\n## This Evening\n\n")
			prevHeading = ""
		}
		prevBucket = t.StartBucket
		if hasHeadings && t.HeadingID != prevHeading {
			if t.HeadingName != "" {
				level := "###"
				if opts.subLevel {
					level = "####"
				}
				fmt.Fprintf(w, "\n%s %s\n\n", level, t.HeadingName)
			} else {
				fmt.Fprintln(w)
			}
			prevHeading = t.HeadingID
		}
		check := " "
		if t.Status == things.StatusCompleted {
			check = "x"
		} else if t.Status == things.StatusCanceled {
			check = "-"
		}
		if opts.Verbose {
			fmt.Fprintf(w, "- [%s] %s `%s`\n", check, t.Name, t.ID)
		} else {
			fmt.Fprintf(w, "- [%s] %s\n", check, t.Name)
		}
	}
}

func PrintTodosJSON(w io.Writer, todos []things.Todo) error {
	if todos == nil {
		todos = []things.Todo{} // [] rather than null, so `jq '.[]'` works
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(todos)
}

// PrintTodo writes a todo as its Markdown document, the one get_todo
// returns and write_todo and `todo update --edit` read back.
func PrintTodo(w io.Writer, t *things.Todo) {
	fmt.Fprint(w, things.TodoToMarkdown(t))
}

func PrintTodoJSON(w io.Writer, t *things.Todo) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(t)
}

func PrintProjectsText(w io.Writer, projects []things.Project, verbose bool) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, p := range projects {
		check := "  "
		if p.Status == things.StatusCompleted {
			check = "x "
		} else if p.Status == things.StatusCanceled {
			check = "- "
		}
		if verbose {
			fmt.Fprintf(tw, "%s%s\t%s\t%s\n", check, p.Name, p.AreaName, p.ID)
		} else {
			fmt.Fprintf(tw, "%s%s\t%s\n", check, p.Name, p.AreaName)
		}
	}
	tw.Flush()
}

func PrintProjectsMarkdown(w io.Writer, projects []things.Project) {
	for _, p := range projects {
		check := " "
		if p.Status == things.StatusCompleted {
			check = "x"
		} else if p.Status == things.StatusCanceled {
			check = "-"
		}
		fmt.Fprintf(w, "- [%s] %s\n", check, p.Name)
	}
}

func PrintProjectsJSON(w io.Writer, projects []things.Project) error {
	if projects == nil {
		projects = []things.Project{} // [] rather than null, so `jq '.[]'` works
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(projects)
}

// PrintProject writes a project's page; text and --md are the same.
func PrintProject(w io.Writer, p *things.Project) {
	fmt.Fprint(w, things.ProjectToMarkdown(p))
}

func PrintProjectJSON(w io.Writer, p *things.Project) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(p)
}

func PrintAreasText(w io.Writer, areas []things.Area, verbose bool) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, a := range areas {
		if verbose {
			fmt.Fprintf(tw, "%s\t%s\n", a.Name, a.ID)
		} else {
			fmt.Fprintln(tw, a.Name)
		}
	}
	tw.Flush()
}

func PrintAreasMarkdown(w io.Writer, areas []things.Area) {
	for _, a := range areas {
		fmt.Fprintf(w, "- %s\n", a.Name)
	}
}

func PrintAreasJSON(w io.Writer, areas []things.Area) error {
	if areas == nil {
		areas = []things.Area{} // [] rather than null, so `jq '.[]'` works
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(areas)
}

func PrintTagsText(w io.Writer, tags []things.Tag, verbose bool) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, t := range tags {
		parent := ""
		if t.ParentTag != "" {
			parent = "(" + t.ParentTag + ")"
		}
		if verbose {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", t.Name, parent, t.ID)
		} else {
			fmt.Fprintf(tw, "%s\t%s\n", t.Name, parent)
		}
	}
	tw.Flush()
}

func PrintTagsMarkdown(w io.Writer, tags []things.Tag) {
	for _, t := range tags {
		if t.ParentTag != "" {
			fmt.Fprintf(w, "- %s (%s)\n", t.Name, t.ParentTag)
		} else {
			fmt.Fprintf(w, "- %s\n", t.Name)
		}
	}
}

func PrintTagsJSON(w io.Writer, tags []things.Tag) error {
	if tags == nil {
		tags = []things.Tag{} // [] rather than null, so `jq '.[]'` works
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(tags)
}

// ViewNameToShowID maps CLI view names to Things URL scheme show IDs.
func ViewNameToShowID(view string) (string, error) {
	mapping := map[string]string{
		"inbox":     "inbox",
		"today":     "today",
		"upcoming":  "upcoming",
		"anytime":   "anytime",
		"someday":   "someday",
		"logbook":   "logbook",
		"deadlines": "deadlines",
		"tomorrow":  "tomorrow",
		"repeating": "repeating",
	}
	id, ok := mapping[strings.ToLower(view)]
	if !ok {
		return "", fmt.Errorf("unknown view: %s (valid: inbox, today, upcoming, anytime, someday, logbook, deadlines, tomorrow, repeating)", view)
	}
	return id, nil
}

// printByDay splits todos, in their order, into runs under one header.
func printByDay(w io.Writer, todos []things.Todo, opts ListOptions, section func(header string, group []things.Todo, first bool)) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	var header string
	var group []things.Todo
	first := true
	flush := func() {
		if len(group) > 0 {
			section(header, group, first)
			first = false
		}
	}
	for _, t := range todos {
		h := dayHeader(t.ActivationDate, now)
		if h != header {
			flush()
			header, group = h, nil
		}
		group = append(group, t)
	}
	flush()
}

// printTodayByParent prints a grouped Today: the morning's groups, then This
// Evening and the evening's groups.
func printTodayByParent(w io.Writer, todos []things.Todo, opts ListOptions, markdown bool) {
	var morning, evening []things.Todo
	for _, t := range todos {
		if t.StartBucket == things.StartBucketEvening {
			evening = append(evening, t)
		} else {
			morning = append(morning, t)
		}
	}
	opts.EveningHeader = false
	printByParent(w, morning, opts, markdown)
	if len(evening) == 0 {
		return
	}
	if markdown {
		fmt.Fprintf(w, "\n## This Evening\n")
	} else {
		fmt.Fprintf(w, "\nThis Evening\n\n")
	}
	printByParent(w, evening, opts, markdown)
}
