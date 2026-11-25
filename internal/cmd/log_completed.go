package cmd

import (
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newLogCompletedCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "log-completed",
		Short: "Move completed and canceled items to the Logbook now",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScript(things.LogCompletedScript)
		},
	}
}
