package cmd

import (
	"fmt"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newProjectShowCmd() *cobra.Command {
	var flagGUI bool

	cmd := &cobra.Command{
		Use:   "show <title_or_id>",
		Short: "Show a project's details",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]

			if err := dryRunNeedsGUI(flagGUI); err != nil {
				return err
			}
			if flagGUI {
				id, err := resolveProject(id)
				if err != nil {
					return err
				}
				b := things.ShowItem(id)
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
			project, err := db.ProjectPage(id)
			if err != nil {
				// An id from `things trash` opens too, marked trashed.
				trashed, terr := db.TrashedProject(id)
				if terr != nil {
					return err
				}
				project = trashed
			}

			if flagJSON {
				return output.PrintProjectJSON(stdout, project)
			}
			// Text and --md are the same page.
			output.PrintProject(stdout, project)
			return nil
		},
	}

	cmd.Flags().BoolVar(&flagGUI, "gui", false, "open in Things.app")

	return cmd
}
