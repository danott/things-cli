package cmd

import (
	"fmt"
	"os"

	"github.com/danott/things-cli/internal/output"
	"github.com/spf13/cobra"
)

func newProjectListCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "list",
		Args:  cobra.NoArgs,
		Short: "List projects",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := getDB()
			if err != nil {
				return err
			}
			projects, err := db.ListProjects()
			if err != nil {
				return err
			}

			if flagJSON {
				return output.PrintProjectsJSON(os.Stdout, projects)
			}
			if flagMarkdown {
				output.PrintProjectsMarkdown(os.Stdout, projects)
				return nil
			}

			if len(projects) == 0 {
				fmt.Fprintln(os.Stderr, "No projects.")
				return nil
			}
			output.PrintProjectsText(os.Stdout, projects, verbose)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show ids")
	return cmd
}
