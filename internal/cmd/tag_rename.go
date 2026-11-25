package cmd

import (
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTagRenameCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rename <old-name> <new-name>",
		Short: "Rename a tag",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScript(things.RenameTag(args[0], args[1]))
		},
	}
}
