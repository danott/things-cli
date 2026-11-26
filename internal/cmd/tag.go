package cmd

import (
	"fmt"

	"github.com/danott/things-cli/internal/output"
	"github.com/spf13/cobra"
)

func newTagCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tag",
		Short: "Manage tags",
	}

	cmd.AddCommand(newTagListCmd())
	cmd.AddCommand(newTagAddCmd())
	cmd.AddCommand(newTagRenameCmd())
	cmd.AddCommand(newTagDeleteCmd())

	return cmd
}

func newTagListCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "list",
		Args:  cobra.NoArgs,
		Short: "List all tags",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := getDB()
			if err != nil {
				return err
			}
			tags, err := db.ListTags()
			if err != nil {
				return err
			}

			if flagJSON {
				return output.PrintTagsJSON(stdout, tags)
			}
			if flagMarkdown {
				output.PrintTagsMarkdown(stdout, tags)
				return nil
			}

			if len(tags) == 0 {
				fmt.Fprintln(stderr, "No tags.")
				return nil
			}
			output.PrintTagsText(stdout, tags, verbose)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show ids")
	return cmd
}
