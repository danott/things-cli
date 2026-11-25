package cmd

import (
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newProjectCompleteCmd() *cobra.Command {
	return newFinishProjectCmd("complete", "Mark a project as completed", things.StatusCompleted, things.CompleteProject)
}

func newProjectCancelCmd() *cobra.Command {
	return newFinishProjectCmd("cancel", "Mark a project as canceled", things.StatusCanceled, things.CancelProject)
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
