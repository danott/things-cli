package cmd

import (
	"fmt"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTodoIncompleteCmd() *cobra.Command {
	var authToken string
	cmd := &cobra.Command{
		Use:   "incomplete <title_or_id>",
		Short: "Mark a completed or canceled todo as incomplete",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token, err := things.ResolveAuthToken(authToken)
			if err != nil {
				return err
			}
			id, err := resolveTodo(args[0])
			if err != nil {
				return err
			}
			b := things.UpdateTodo(id, token, things.UpdateTodoOptions{Status: things.StatusPtr(things.StatusOpen)})
			if flagDryRun {
				fmt.Println(b.Redacted())
				return nil
			}
			return b.Open()
		},
	}
	cmd.Flags().StringVar(&authToken, "auth-token", "", "Things auth token (overrides env/keychain)")
	return cmd
}

func newTodoCompleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "complete <title_or_id>",
		Short: "Mark a todo as completed",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveTodo(args[0])
			if err != nil {
				return err
			}
			return runScript(things.CompleteTodo(id))
		},
	}
}

func newTodoCancelCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "cancel <title_or_id>",
		Short: "Mark a todo as canceled",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveTodo(args[0])
			if err != nil {
				return err
			}
			return runScript(things.CancelTodo(id))
		},
	}
}

func newTodoDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <title_or_id>",
		Short: "Move a todo to Trash",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveTodo(args[0])
			if err != nil {
				return err
			}
			return runScript(things.DeleteTodo(id))
		},
	}
}
