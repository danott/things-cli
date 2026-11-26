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
		Long: `Find things by part of their name, grouped as Things' Quick Find groups them:
Lists, Areas, Projects, Tags and To-Dos, each in Things' order. Matching ignores
case and accents. --deep also searches notes, checklists and finished items,
as Continue Search does, in a last group that says what matched.`,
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
	cmd.Flags().BoolVar(&deep, "deep", false, "also search notes, checklists and finished items")
	cmd.Flags().BoolVar(&gui, "gui", false, "open Things' search window instead")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show ids")
	return cmd
}

func printFind(r things.FindResult, verbose, markdown bool) {
	type row struct{ name, id, note string }
	var groups []struct {
		title string
		rows  []row
	}
	add := func(title string, rows []row) {
		if len(rows) > 0 {
			groups = append(groups, struct {
				title string
				rows  []row
			}{title, rows})
		}
	}
	var rows []row
	for _, l := range r.Lists {
		rows = append(rows, row{l.Name, l.ID, ""})
	}
	add("Lists", rows)
	rows = nil
	for _, a := range r.Areas {
		rows = append(rows, row{a.Name, a.ID, ""})
	}
	add("Areas", rows)
	rows = nil
	for _, p := range r.Projects {
		rows = append(rows, row{p.Name, p.ID, p.AreaName})
	}
	add("Projects", rows)
	rows = nil
	for _, t := range r.Tags {
		rows = append(rows, row{t.Name, t.ID, ""})
	}
	add("Tags", rows)
	rows = nil
	for _, t := range r.Todos {
		where := t.ProjectName
		if where == "" {
			where = t.AreaName
		}
		rows = append(rows, row{t.Name, t.ID, where})
	}
	add("To-Dos", rows)
	rows = nil
	for _, m := range r.More {
		note := "in " + m.Matched
		if m.Status != things.StatusOpen {
			note += ", " + string(m.Status)
		}
		rows = append(rows, row{m.Name, m.ID, note})
	}
	add("More", rows)
	if len(groups) == 0 {
		fmt.Fprintln(stderr, "Nothing found.")
		return
	}
	for i, g := range groups {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		if markdown {
			fmt.Fprintf(stdout, "## %s\n\n", g.title)
		} else {
			fmt.Fprintf(stdout, "%s\n\n", g.title)
		}
		tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		for _, r := range g.rows {
			line := "  " + r.name
			if markdown {
				line = "- " + r.name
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
}
