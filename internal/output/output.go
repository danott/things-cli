package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/danott/things-cli/internal/things"
)

// ListOptions controls how a list of todos prints.
type ListOptions struct {
	Verbose bool // show ids
	// EveningHeader prints This Evening above the first evening todo. Only
	// the Today view sorts by bucket, so only it should set this.
	EveningHeader bool
}

func PrintTodosText(w io.Writer, todos []things.Todo, opts ListOptions) {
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
		if opts.Verbose {
			fmt.Fprintf(tw, "%s%s\t%s\n", check, t.Name, t.ID)
		} else {
			fmt.Fprintf(tw, "%s%s\n", check, t.Name)
		}
	}
	tw.Flush()
}

func PrintTodosMarkdown(w io.Writer, todos []things.Todo, opts ListOptions) {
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
				fmt.Fprintf(w, "\n### %s\n\n", t.HeadingName)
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

func PrintProjectText(w io.Writer, p *things.Project) {
	fmt.Fprint(w, things.ProjectToMarkdown(p))
}

func PrintProjectMarkdown(w io.Writer, p *things.Project) {
	fmt.Fprintln(w, "---")
	fmt.Fprintf(w, "id: %s\n", p.ID)
	fmt.Fprintf(w, "status: %s\n", p.Status)
	if p.AreaName != "" {
		fmt.Fprintf(w, "area: %s\n", p.AreaName)
	}
	if p.TagNames != "" {
		fmt.Fprintf(w, "tags: %s\n", p.TagNames)
	}
	if p.ActivationDate != nil {
		fmt.Fprintf(w, "when: %s\n", p.ActivationDate.Format("2006-01-02"))
	}
	if p.DueDate != nil {
		fmt.Fprintf(w, "deadline: %s\n", p.DueDate.Format("2006-01-02"))
	}
	fmt.Fprintln(w, "---")
	fmt.Fprintf(w, "\n# %s\n", p.Name)
	if p.Notes != "" {
		fmt.Fprintf(w, "\n%s\n", p.Notes)
	}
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

// ViewNameToListName maps CLI view names to Things list names.
func ViewNameToListName(view string) (string, error) {
	mapping := map[string]string{
		"inbox":    "Inbox",
		"today":    "Today",
		"upcoming": "Upcoming",
		"anytime":  "Anytime",
		"someday":  "Someday",
		"logbook":  "Logbook",
		"trash":    "Trash",
		"tomorrow": "Tomorrow",
	}
	name, ok := mapping[strings.ToLower(view)]
	if !ok {
		return "", fmt.Errorf("unknown view: %s (valid: inbox, today, upcoming, anytime, someday, logbook, tomorrow)", view)
	}
	return name, nil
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
	}
	id, ok := mapping[strings.ToLower(view)]
	if !ok {
		return "", fmt.Errorf("unknown view: %s (valid: inbox, today, upcoming, anytime, someday, logbook, deadlines, tomorrow)", view)
	}
	return id, nil
}
