package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

// areaPage is an area as its page in Things shows it: loose todos, then
// open projects.
type areaPage struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Todos    []things.Todo    `json:"todos"`
	Projects []things.Project `json:"projects"`
}

func newAreaShowCmd() *cobra.Command {
	var gui, verbose bool
	cmd := &cobra.Command{
		Use:   "show <name_or_id>",
		Short: "Show an area's page: its todos, then its open projects with progress",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := dryRunNeedsGUI(gui); err != nil {
				return err
			}
			db, err := getDB()
			if err != nil {
				return err
			}
			area, err := db.ResolveArea(args[0])
			if err != nil {
				return err
			}
			if gui {
				b := things.ShowItem(area.ID)
				if flagDryRun {
					fmt.Fprintln(stdout, b.Redacted())
					return nil
				}
				return b.OpenForeground()
			}
			page := areaPage{ID: area.ID, Name: area.Name, Todos: []things.Todo{}, Projects: []things.Project{}}
			todos, err := db.Todos(things.TodoQuery{Area: area.ID})
			if err != nil {
				return err
			}
			page.Todos = append(page.Todos, todos...)
			projects, err := db.ListProjects()
			if err != nil {
				return err
			}
			for _, p := range projects {
				if p.AreaID == area.ID {
					page.Projects = append(page.Projects, p)
				}
			}
			switch {
			case flagJSON:
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(page)
			case flagMarkdown:
				fmt.Fprintf(stdout, "# %s\n\n", page.Name)
				output.PrintTodosMarkdown(stdout, page.Todos, output.ListOptions{Verbose: verbose})
				if len(page.Projects) > 0 {
					fmt.Fprint(stdout, "\n## Projects\n\n")
					for _, p := range page.Projects {
						fmt.Fprintf(stdout, "- %s%s\n", p.Name, progressText(p))
					}
				}
			default:
				fmt.Fprintf(stdout, "%s\n\n", page.Name)
				output.PrintTodosText(stdout, page.Todos, output.ListOptions{Verbose: verbose})
				if len(page.Projects) > 0 {
					if len(page.Todos) > 0 {
						fmt.Fprintln(stdout)
					}
					for _, p := range page.Projects {
						if verbose {
							fmt.Fprintf(stdout, "  %s%s  %s\n", p.Name, progressText(p), p.ID)
						} else {
							fmt.Fprintf(stdout, "  %s%s\n", p.Name, progressText(p))
						}
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&gui, "gui", false, "open the area in Things.app")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show ids")
	return cmd
}

func progressText(p things.Project) string {
	if p.Progress == nil || p.Progress.Total == 0 {
		return ""
	}
	return fmt.Sprintf("  %d/%d", p.Progress.Done, p.Progress.Total)
}
