package cmd

import (
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTagDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a tag",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScript(things.DeleteTag(args[0]))
		},
	}
}
