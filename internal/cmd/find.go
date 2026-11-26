package cmd

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newFindCmd() *cobra.Command {
	var deep, gui, verbose bool
	cmd := &cobra.Command{
		Use:   "find <query>",
		Short: "Find lists, areas, projects, tags and to-dos by name, like Quick Find",
		Long: `Find things by part of their name, as Things' Quick Find does: lists, areas,
projects and tags first, then to-dos, open or finished but not yet logged,
repeating ones included. Any part of a name matches, ignoring case and accents;
headings don't. --deep does what Continue Search does: to-dos also match by
notes or checklist, and a Logbook section adds logged items with their dates.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := strings.Join(args, " ")
			if err := dryRunNeedsGUI(gui); err != nil {
				return err
			}
			if gui {
				b := things.Search(query)
				if flagDryRun {
					fmt.Fprintln(stdout, b.Redacted())
					return nil
				}
				return b.OpenForeground()
			}
			db, err := getDB()
			if err != nil {
				return err
			}
			r, err := db.Find(query, deep)
			if err != nil {
				return err
			}
			if flagJSON {
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(r)
			}
			printFind(r, verbose, flagMarkdown)
			return nil
		},
	}
	cmd.Flags().BoolVar(&deep, "deep", false, "also search notes, checklists and the Logbook, like Continue Search")
	cmd.Flags().BoolVar(&gui, "gui", false, "open Things' search window instead")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show ids")
	return cmd
}

// printFind prints as Quick Find shows it: lists, areas, projects and
// tags first, then to-dos with where they are, then (with --deep) the
// Logbook with dates.
func printFind(r things.FindResult, verbose, markdown bool) {
	type row struct{ mark, name, note, id string }
	var top, todos, logbook []row
	for _, l := range r.Lists {
		top = append(top, row{"", l.Name, "list", l.ID})
	}
	for _, a := range r.Areas {
		top = append(top, row{"", a.Name, "area", a.ID})
	}
	for _, p := range r.Projects {
		top = append(top, row{"", p.Name, "project", p.ID})
	}
	for _, t := range r.Tags {
		top = append(top, row{"", t.Name, "tag", t.ID})
	}
	todoRow := func(t things.FindTodo, dated bool) row {
		mark := "[ ]"
		switch t.Status {
		case things.StatusCompleted:
			mark = "[x]"
		case things.StatusCanceled:
			mark = "[-]"
		}
		var notes []string
		if dated {
			stop := t.CompletionDate
			if stop == nil {
				stop = t.CancellationDate
			}
			if stop != nil {
				notes = append(notes, stop.Local().Format("2006-01-02"))
			}
		}
		if where := t.ProjectName; where != "" {
			notes = append(notes, where)
		} else if t.AreaName != "" {
			notes = append(notes, t.AreaName)
		}
		if t.Repeating {
			notes = append(notes, "repeating")
		}
		if t.Matched != "name" {
			notes = append(notes, "in "+t.Matched)
		}
		return row{mark, t.Name, strings.Join(notes, ", "), t.ID}
	}
	for _, t := range r.Todos {
		todos = append(todos, todoRow(t, false))
	}
	for _, t := range r.Logbook {
		logbook = append(logbook, todoRow(t, true))
	}
	if len(top)+len(todos)+len(logbook) == 0 {
		fmt.Fprintln(stderr, "Nothing found.")
		return
	}
	section := func(title string, rows []row, first bool) {
		if len(rows) == 0 {
			return
		}
		if !first {
			fmt.Fprintln(stdout)
		}
		if title != "" {
			if markdown {
				fmt.Fprintf(stdout, "## %s\n\n", title)
			} else {
				fmt.Fprintf(stdout, "%s\n\n", title)
			}
		}
		tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		for _, r := range rows {
			line := "  " + r.name
			if r.mark != "" {
				line = r.mark + " " + r.name
			}
			if markdown {
				if r.mark != "" {
					line = "- " + r.mark + " " + r.name
				} else {
					line = "- " + r.name
				}
			}
			if r.note != "" {
				line += "\t" + r.note
			}
			if verbose {
				line += "\t" + r.id
			}
			fmt.Fprintln(tw, line)
		}
		tw.Flush()
	}
	section("", top, true)
	section("", todos, len(top) == 0)
	section("Logbook", logbook, len(top)+len(todos) == 0)
}
