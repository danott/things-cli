package cmd

import (
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newProjectCompleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "complete <title_or_id>",
		Short: "Mark a project as completed",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveProject(args[0])
			if err != nil {
				return err
			}
			return runScript(things.CompleteProject(id))
		},
	}
}

func newProjectCancelCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "cancel <title_or_id>",
		Short: "Mark a project as canceled",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveProject(args[0])
			if err != nil {
				return err
			}
			return runScript(things.CancelProject(id))
		},
	}
}

func newProjectDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <title_or_id>",
		Short: "Move a project to Trash",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveProject(args[0])
			if err != nil {
				return err
			}
			return runScript(things.DeleteProject(id))
		},
	}
}
