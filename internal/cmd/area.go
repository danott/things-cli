package cmd

import (
	"fmt"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newAreaCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "area",
		Short: "Manage areas",
	}

	cmd.AddCommand(newAreaListCmd())
	cmd.AddCommand(newAreaShowCmd())
	cmd.AddCommand(newAreaAddCmd())
	cmd.AddCommand(newAreaRenameCmd())
	cmd.AddCommand(newAreaDeleteCmd())

	return cmd
}

func newAreaListCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "list",
		Args:  cobra.NoArgs,
		Short: "List all areas",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := getDB()
			if err != nil {
				return err
			}
			areas, err := db.ListAreas()
			if err != nil {
				return err
			}

			if flagJSON {
				return output.PrintAreasJSON(stdout, areas)
			}
			if flagMarkdown {
				output.PrintAreasMarkdown(stdout, areas)
				return nil
			}

			if len(areas) == 0 {
				fmt.Fprintln(stderr, "No areas.")
				return nil
			}
			output.PrintAreasText(stdout, areas, verbose)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show ids")
	return cmd
}

func newAreaAddCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add <name>",
		Short: "Create a new area",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScript(things.CreateArea(args[0]))
		},
	}
}

func newAreaRenameCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rename <old-name> <new-name>",
		Short: "Rename an area",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScript(things.RenameArea(args[0], args[1]))
		},
	}
}
