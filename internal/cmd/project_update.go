package cmd

import (
	"fmt"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newProjectUpdateCmd() *cobra.Command {
	var (
		opts      things.UpdateProjectOptions
		authToken string
	)

	cmd := &cobra.Command{
		Use:   "update <title_or_id>",
		Short: "Update an existing project",
		Long:  "Update a project by title or ID. Requires an auth token.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token, err := things.ResolveAuthToken(authToken)
			if err != nil {
				return err
			}

			if !anyChanged(cmd, "title", "notes", "append-notes", "prepend-notes", "when", "deadline", "tags", "add-tags", "area", "area-id") {
				return fmt.Errorf("nothing to update: pass a field flag")
			}
			db, err := getDB()
			if err != nil {
				return err
			}
			project, err := db.GetProject(args[0])
			if err != nil {
				return err
			}
			if opts.AppendNotes != "" {
				_, opts.AppendNotes = things.AppendedNotes(project.Notes, opts.AppendNotes)
			}
			b := things.UpdateProject(project.ID, token, opts)
			clearEmptyFlags(cmd, b, "deadline", "notes")
			if flagDryRun {
				fmt.Fprintln(stdout, b.Redacted())
				return nil
			}
			return b.Open()
		},
	}

	cmd.Flags().StringVar(&authToken, "auth-token", "", "Things auth token (overrides env/keychain)")
	cmd.Flags().StringVar(&opts.Title, "title", "", "new title")
	cmd.Flags().StringVar(&opts.Notes, "notes", "", "replace notes")
	cmd.Flags().StringVar(&opts.AppendNotes, "append-notes", "", "append a paragraph to the notes, after a blank line")
	cmd.Flags().StringVar(&opts.PrependNotes, "prepend-notes", "", "prepend to notes")
	cmd.Flags().StringVar(&opts.When, "when", "", "when to start")
	cmd.Flags().StringVar(&opts.Deadline, "deadline", "", "deadline (YYYY-MM-DD)")
	cmd.Flags().StringVar(&opts.Tags, "tags", "", "replace all tags (comma-separated)")
	cmd.Flags().StringVar(&opts.AddTags, "add-tags", "", "add tags without removing existing (comma-separated)")
	cmd.Flags().StringVar(&opts.Area, "area", "", "move to area by name")
	cmd.Flags().StringVar(&opts.AreaID, "area-id", "", "move to area by ID")
	cmd.Flags().BoolVar(&opts.Reveal, "reveal", false, "navigate to the updated project in Things")

	return cmd
}
