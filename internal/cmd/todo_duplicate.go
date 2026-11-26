package cmd

import (
	"fmt"
	"time"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTodoDuplicateCmd() *cobra.Command {
	var (
		opts      things.UpdateTodoOptions
		authToken string
		noWait    bool
	)

	cmd := &cobra.Command{
		Use:   "duplicate <title_or_id>",
		Short: "Duplicate a todo",
		Long:  "Duplicate a todo by title or ID. Requires an auth token. Optional flags modify the copy.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token, err := things.ResolveAuthToken(authToken)
			if err != nil {
				return err
			}
			db, err := getDB()
			if err != nil {
				return err
			}
			original, err := db.GetTodo(args[0])
			if err != nil {
				return err
			}
			opts.Duplicate = true
			b := things.UpdateTodo(original.ID, token, opts)
			if flagDryRun {
				fmt.Fprintln(stdout, b.Redacted())
				return nil
			}
			if err := things.CheckNames(db, splitComma(opts.Tags), opts.List); err != nil {
				return err
			}
			if noWait {
				return b.Open()
			}
			// The copy shows up as a new todo with the copy's title.
			title := original.Name
			if opts.Title != "" {
				title = opts.Title
			}
			checks := things.UpdateChecks(opts, time.Now())
			return waitCreate(db, title, opens(b), checks)
		},
	}

	cmd.Flags().StringVar(&authToken, "auth-token", "", "Things auth token (overrides env/keychain)")
	addNoWaitFlag(cmd, &noWait)
	cmd.Flags().StringVar(&opts.Title, "title", "", "title for the copy")
	cmd.Flags().StringVar(&opts.Notes, "notes", "", "notes for the copy")
	cmd.Flags().StringVar(&opts.When, "when", "", "when for the copy: today, tomorrow, evening, anytime, someday or YYYY-MM-DD; add @HH:MM for a reminder. Things won't change when on a repeating todo")
	cmd.Flags().StringVar(&opts.Deadline, "deadline", "", "deadline for the copy (YYYY-MM-DD)")
	cmd.Flags().StringVar(&opts.Tags, "tags", "", "tags for the copy (comma-separated)")
	cmd.Flags().StringVar(&opts.List, "list", "", "move copy to project or area by name")
	cmd.Flags().StringVar(&opts.ListID, "list-id", "", "move copy to project or area by ID")

	return cmd
}
