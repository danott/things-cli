package cmd

import (
	"fmt"
	"os"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTodoListCmd() *cobra.Command {
	var flagProject, flagArea, flagTag string
	var flagIncludeCompleted, flagVerbose bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List todos in a project or area, or with a tag",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if flagProject != "" && flagArea != "" {
				return fmt.Errorf("give --project or --area, not both")
			}
			if flagProject == "" && flagArea == "" && flagTag == "" {
				return fmt.Errorf("one of --project, --area, or --tag is required")
			}
			db, err := getDB()
			if err != nil {
				return err
			}
			// Resolve names first, so an unknown or ambiguous one is an
			// error rather than an empty list, then query by id.
			q := things.TodoQuery{IncludeCompleted: flagIncludeCompleted}
			if flagProject != "" {
				p, err := db.GetProject(flagProject)
				if err != nil {
					return err
				}
				q.Project = p.ID
			}
			if flagArea != "" {
				a, err := db.ResolveArea(flagArea)
				if err != nil {
					return err
				}
				q.Area = a.ID
			}
			if err := resolveTagQuery(db, &q, flagTag); err != nil {
				return err
			}
			todos, err := db.Todos(q)
			if err != nil {
				return err
			}

			if flagJSON {
				return output.PrintTodosJSON(os.Stdout, todos)
			}
			if flagMarkdown {
				output.PrintTodosMarkdown(os.Stdout, todos, output.ListOptions{Verbose: flagVerbose})
				return nil
			}

			if len(todos) == 0 {
				fmt.Fprintln(os.Stderr, "No todos.")
				return nil
			}
			output.PrintTodosText(os.Stdout, todos, output.ListOptions{Verbose: flagVerbose})
			return nil
		},
	}

	cmd.Flags().StringVar(&flagProject, "project", "", "filter by project title or ID")
	cmd.Flags().StringVar(&flagArea, "area", "", "filter by area title or ID")
	cmd.Flags().StringVar(&flagTag, "tag", "", "only todos with this tag (title or ID); combines with --project or --area")
	cmd.Flags().BoolVarP(&flagVerbose, "verbose", "v", false, "show todo ids")
	cmd.Flags().BoolVar(&flagIncludeCompleted, "include-completed", false, "also todos completed or canceled since Things last logged")

	return cmd
}
