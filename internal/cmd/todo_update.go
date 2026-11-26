package cmd

import (
	"fmt"
	"time"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTodoUpdateCmd() *cobra.Command {
	var (
		opts      things.UpdateTodoOptions
		authToken string
		flagEdit  bool
		flagFile  string
		noWait    bool
	)

	cmd := &cobra.Command{
		Use:   "update [<title_or_id>]",
		Short: "Update an existing todo",
		Long: `Update a todo by title or ID. Requires an auth token.

--edit opens the todo's Markdown document in your editor; --file reads an
edited document from a file or stdin (-), taking the todo from the argument
or else the document's id:. Either way only what changed is sent.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token, err := things.ResolveAuthToken(authToken)
			if err != nil {
				return err
			}

			if flagEdit || flagFile != "" {
				db, err := getDB()
				if err != nil {
					return err
				}
				var src, target string
				if flagFile != "" {
					if src, err = readDocument(flagFile); err != nil {
						return err
					}
					target = things.DocumentID(src)
				}
				if len(args) == 1 {
					target = args[0]
				}
				if target == "" {
					return fmt.Errorf("name the todo: pass its title or id, or put id: in the document")
				}
				todo, err := db.GetTodo(target)
				if err != nil {
					return err
				}
				if id := things.DocumentID(src); flagFile != "" && id != "" && id != todo.ID {
					return fmt.Errorf("the document's id: %s isn't the todo %q (%s)", id, target, todo.ID)
				}
				if flagEdit {
					if src, err = openInEditor(things.TodoToMarkdown(todo)); err != nil {
						return err
					}
				}
				change, _, err := things.DiffTodo(todo, src)
				if err != nil {
					return err
				}
				if change.Empty() {
					fmt.Fprintln(stdout, "No changes")
					return nil
				}
				urls, err := change.URLs(token)
				if err != nil {
					return err
				}
				if flagDryRun {
					for _, b := range urls {
						fmt.Fprintln(stdout, b.Redacted())
					}
					return nil
				}
				if err := things.CheckNames(db, change.Tags, change.List); err != nil {
					return err
				}
				if noWait {
					return opens(urls...)()
				}
				return waitUpdate(db, todo.ID, opens(urls...), change.Checks(time.Now()))
			}

			if len(args) == 0 {
				return fmt.Errorf("name the todo to update")
			}
			if !anyChanged(cmd, updateFields...) {
				return fmt.Errorf("nothing to update: pass a field flag, --edit or --file")
			}
			db, err := getDB()
			if err != nil {
				return err
			}
			todo, err := db.GetTodo(args[0])
			if err != nil {
				return err
			}
			if todo.Repeats == "template" && (opts.When != "" || cmd.Flags().Changed("deadline")) {
				return fmt.Errorf("Things won't change when or the deadline of a repeating todo; edit the repeat in Things")
			}
			if opts.AppendNotes != "" {
				_, opts.AppendNotes = things.AppendedNotes(todo.Notes, opts.AppendNotes)
			}
			b := things.UpdateTodo(todo.ID, token, opts)
			cleared := clearEmptyFlags(cmd, b, "deadline", "notes")
			if flagDryRun {
				fmt.Fprintln(stdout, b.Redacted())
				return nil
			}
			if err := things.CheckNames(db, append(splitComma(opts.Tags), splitComma(opts.AddTags)...), opts.List); err != nil {
				return err
			}
			if noWait {
				return b.Open()
			}
			checks := things.UpdateChecks(opts, time.Now())
			for _, name := range cleared {
				if name == "deadline" {
					checks = append(checks, things.DeadlineCheck(""))
				} else {
					checks = append(checks, things.NotesCheck(""))
				}
			}
			return waitUpdate(db, todo.ID, opens(b), checks)
		},
	}

	cmd.Flags().BoolVar(&flagEdit, "edit", false, "open $EDITOR with current todo contents")
	cmd.Flags().StringVar(&flagFile, "file", "", "read the edited Markdown document from a file, or - for stdin")
	addNoWaitFlag(cmd, &noWait)
	cmd.Flags().StringVar(&authToken, "auth-token", "", "Things auth token (overrides env/keychain)")
	cmd.Flags().StringVar(&opts.Title, "title", "", "new title")
	cmd.Flags().StringVar(&opts.Notes, "notes", "", "replace notes")
	cmd.Flags().StringVar(&opts.AppendNotes, "append-notes", "", "append a paragraph to the notes, after a blank line")
	cmd.Flags().StringVar(&opts.PrependNotes, "prepend-notes", "", "prepend to notes")
	cmd.Flags().StringVar(&opts.When, "when", "", "when to do it: today, tomorrow, evening, anytime, someday or YYYY-MM-DD; add @HH:MM for a reminder. Things won't change when on a repeating todo")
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

	cmd.MarkFlagsMutuallyExclusive("edit", "file")
	exclusiveWith(cmd, "edit", updateFields...)
	exclusiveWith(cmd, "file", updateFields...)

	return cmd
}

// updateFields are todo update's field flags; --auth-token and --reveal
// don't count as a change.
var updateFields = []string{"title", "notes", "append-notes", "prepend-notes", "when", "deadline", "tags", "add-tags",
	"checklist-items", "append-checklist-items", "prepend-checklist-items", "list", "list-id", "heading", "heading-id"}

func anyChanged(cmd *cobra.Command, names ...string) bool {
	for _, n := range names {
		if cmd.Flags().Changed(n) {
			return true
		}
	}
	return false
}
