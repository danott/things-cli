package cmd

import (
	"fmt"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTodoUpdateCmd() *cobra.Command {
	var (
		opts      things.UpdateTodoOptions
		authToken string
		flagEdit  bool
	)

	cmd := &cobra.Command{
		Use:   "update <title_or_id>",
		Short: "Update an existing todo",
		Long:  "Update a todo by title or ID. Requires an auth token.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token, err := things.ResolveAuthToken(authToken)
			if err != nil {
				return err
			}

			if flagEdit {
				db, err := getDB()
				if err != nil {
					return err
				}
				todo, err := db.GetTodo(args[0])
				if err != nil {
					return err
				}
				src, err := openInEditor(things.TodoToMarkdown(todo))
				if err != nil {
					return err
				}
				change, _, err := things.DiffTodo(todo, src)
				if err != nil {
					return err
				}
				if change.Empty() {
					fmt.Println("No changes")
					return nil
				}
				urls, err := change.URLs(token)
				if err != nil {
					return err
				}
				for _, b := range urls {
					if flagDryRun {
						fmt.Println(b.Redacted())
						continue
					}
					if err := b.Open(); err != nil {
						return err
					}
				}
				return nil
			}

			db, err := getDB()
			if err != nil {
				return err
			}
			todo, err := db.GetTodo(args[0])
			if err != nil {
				return err
			}
			if opts.AppendNotes != "" {
				_, opts.AppendNotes = things.AppendedNotes(todo.Notes, opts.AppendNotes)
			}
			b := things.UpdateTodo(todo.ID, token, opts)
			clearEmptyFlags(cmd, b, "deadline", "notes")
			if flagDryRun {
				fmt.Println(b.Redacted())
				return nil
			}
			return b.Open()
		},
	}

	cmd.Flags().BoolVar(&flagEdit, "edit", false, "open $EDITOR with current todo contents")
	cmd.Flags().StringVar(&authToken, "auth-token", "", "Things auth token (overrides env/keychain)")
	cmd.Flags().StringVar(&opts.Title, "title", "", "new title")
	cmd.Flags().StringVar(&opts.Notes, "notes", "", "replace notes")
	cmd.Flags().StringVar(&opts.AppendNotes, "append-notes", "", "append a paragraph to the notes, after a blank line")
	cmd.Flags().StringVar(&opts.PrependNotes, "prepend-notes", "", "prepend to notes")
	cmd.Flags().StringVar(&opts.When, "when", "", "when to do it")
	cmd.Flags().StringVar(&opts.Deadline, "deadline", "", "deadline (YYYY-MM-DD)")
	cmd.Flags().StringVar(&opts.Tags, "tags", "", "replace all tags (comma-separated)")
	cmd.Flags().StringVar(&opts.AddTags, "add-tags", "", "add tags without removing existing (comma-separated)")
	cmd.Flags().StringVar(&opts.ChecklistItems, "checklist-items", "", "replace checklist items (newline-separated)")
	cmd.Flags().StringVar(&opts.AppendChecklistItems, "append-checklist-items", "", "append checklist items")
	cmd.Flags().StringVar(&opts.PrependChecklistItems, "prepend-checklist-items", "", "prepend checklist items")
	cmd.Flags().StringVar(&opts.List, "list", "", "move to project or area by name")
	cmd.Flags().StringVar(&opts.ListID, "list-id", "", "move to project or area by ID")
	cmd.Flags().StringVar(&opts.Heading, "heading", "", "move to heading by name")
	cmd.Flags().StringVar(&opts.HeadingID, "heading-id", "", "move to heading by ID")
	cmd.Flags().BoolVar(&opts.Reveal, "reveal", false, "navigate to the updated todo in Things")

	return cmd
}
