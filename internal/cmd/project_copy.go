package cmd

import (
	"fmt"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newProjectIncompleteCmd() *cobra.Command {
	var authToken string
	cmd := &cobra.Command{
		Use:   "incomplete <title_or_id>",
		Short: "Reopen a completed or canceled project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token, err := things.ResolveAuthToken(authToken)
			if err != nil {
				return err
			}
			id, err := resolveProject(args[0])
			if err != nil {
				return err
			}
			b := things.UpdateProject(id, token, things.UpdateProjectOptions{Status: things.StatusPtr(things.StatusOpen)})
			if flagDryRun {
				fmt.Fprintln(stdout, b.Redacted())
				return nil
			}
			return b.Open()
		},
	}
	cmd.Flags().StringVar(&authToken, "auth-token", "", "Things auth token (overrides env/keychain)")
	return cmd
}

func newProjectDuplicateCmd() *cobra.Command {
	var opts things.UpdateProjectOptions
	var authToken string
	cmd := &cobra.Command{
		Use:   "duplicate <title_or_id>",
		Short: "Copy a project, with its headings, todos and checklists",
		Long: `Copy a project. The copy keeps its headings, open and completed todos (with
their completion dates) and their checklist items; the flags change the copy.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token, err := things.ResolveAuthToken(authToken)
			if err != nil {
				return err
			}
			id, err := resolveProject(args[0])
			if err != nil {
				return err
			}
			opts.Duplicate = true
			b := things.UpdateProject(id, token, opts)
			if flagDryRun {
				fmt.Fprintln(stdout, b.Redacted())
				return nil
			}
			return b.Open()
		},
	}
	cmd.Flags().StringVar(&authToken, "auth-token", "", "Things auth token (overrides env/keychain)")
	cmd.Flags().StringVar(&opts.Title, "title", "", "title for the copy")
	cmd.Flags().StringVar(&opts.When, "when", "", "when for the copy")
	cmd.Flags().StringVar(&opts.Deadline, "deadline", "", "deadline for the copy (YYYY-MM-DD)")
	cmd.Flags().StringVar(&opts.Tags, "tags", "", "tags for the copy (comma-separated)")
	cmd.Flags().StringVar(&opts.Area, "area", "", "area for the copy")
	return cmd
}
