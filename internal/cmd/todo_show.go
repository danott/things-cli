package cmd

import (
	"fmt"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTodoShowCmd() *cobra.Command {
	var flagGUI bool

	cmd := &cobra.Command{
		Use:   "show <title_or_id>",
		Short: "Show a todo's details",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]

			if err := dryRunNeedsGUI(flagGUI); err != nil {
				return err
			}
			if flagGUI {
				db, err := getDB()
				if err != nil {
					return err
				}
				todo, err := db.GetTodo(id)
				if err != nil {
					return err
				}
				b := things.ShowItem(todo.ID)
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

			todo, err := db.GetTodo(id)
			if err != nil {
				// An id from `things trash` opens too, marked trashed.
				// GetTodo finds every live todo by id, so one it can't
				// find but TrashedTodo can is in the Trash.
				trashed, terr := db.TrashedTodo(id)
				if terr != nil {
					return err
				}
				todo = trashed
				todo.Trashed = true
			}

			if flagJSON {
				return output.PrintTodoJSON(stdout, todo)
			}
			// Plain and --md print the same document.
			output.PrintTodo(stdout, todo)
			return nil
		},
	}

	cmd.Flags().BoolVar(&flagGUI, "gui", false, "open in Things.app")

	return cmd
}
