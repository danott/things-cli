package cmd

import (
	"fmt"
	"time"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTodoAddCmd() *cobra.Command {
	var (
		opts                        things.AddTodoOptions
		flagEdit                    bool
		flagCompleted, flagCanceled bool
		flagCompletedAt             string
		flagFile                    string
		flagNoWait                  bool
	)

	cmd := &cobra.Command{
		Use:   "add [title]",
		Short: "Add a new todo",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if flagEdit || flagFile != "" {
				var src string
				var err error
				if flagFile != "" {
					if len(args) == 1 {
						return fmt.Errorf("--file takes the title from the document, not an argument")
					}
					if src, err = readDocument(flagFile); err != nil {
						return err
					}
					if id := things.DocumentID(src); id != "" {
						return fmt.Errorf("the document has id: %s, so it's an existing todo; use `things todo update --file` to change it", id)
					}
				} else {
					title := ""
					if len(args) == 1 {
						title = args[0]
					}
					if src, err = openInEditor(things.BlankTodoMarkdown(title)); err != nil {
						return err
					}
				}
				title, docOpts, items, b, err := things.AddFromMarkdown(src)
				if err != nil {
					return err
				}
				return addTodo(b, title, docOpts, items, flagNoWait)
			}

			if len(args) == 0 && opts.ShowQuickEntry {
				// Every add parameter is optional; Quick Entry opens empty.
				b := things.AddTodo("", opts)
				if flagDryRun {
					fmt.Fprintln(stdout, b.Redacted())
					return nil
				}
				return b.Open()
			}
			if len(args) == 0 {
				return fmt.Errorf("title required (or use --edit, --file or --show-quick-entry)")
			}
			switch {
			case flagCompleted:
				opts.Status = things.StatusPtr(things.StatusCompleted)
			case flagCanceled:
				opts.Status = things.StatusPtr(things.StatusCanceled)
			}
			if flagCompletedAt != "" {
				if opts.Status == nil {
					return fmt.Errorf("--completed-at needs --completed or --canceled")
				}
				at, err := things.ParseCompletedAt(flagCompletedAt, time.Now())
				if err != nil {
					return err
				}
				opts.CompletionDate = things.CompletionDateParam(at)
			}
			// The add URL takes completed, canceled and a zoned
			// completion-date too, with no auth token.
			if opts.ShowQuickEntry {
				flagNoWait = true // Quick Entry waits for a person
			}
			return addTodo(things.AddTodo(args[0], opts), args[0], opts, nil, flagNoWait)
		},
	}

	cmd.Flags().BoolVar(&flagEdit, "edit", false, "open $EDITOR to compose the todo")
	cmd.Flags().StringVar(&opts.Notes, "notes", "", "notes for the todo")
	cmd.Flags().StringVar(&opts.When, "when", "", "when to do it: today, tomorrow, evening, anytime, someday or YYYY-MM-DD; add @HH:MM for a reminder. Things won't change when on a repeating todo")
	cmd.Flags().StringVar(&opts.Deadline, "deadline", "", "deadline (YYYY-MM-DD)")
	cmd.Flags().StringVar(&opts.Tags, "tags", "", "comma-separated tag names")
	cmd.Flags().StringVar(&opts.ChecklistItems, "checklist-items", "", "newline-separated checklist items")
	cmd.Flags().StringVar(&opts.List, "list", "", "project or area name to add to")
	cmd.Flags().StringVar(&opts.ListID, "list-id", "", "project or area ID to add to")
	cmd.Flags().StringVar(&opts.Heading, "heading", "", "heading within a project")
	cmd.Flags().StringVar(&opts.HeadingID, "heading-id", "", "heading ID within a project")
	cmd.Flags().BoolVar(&opts.Reveal, "reveal", false, "navigate to the created todo in Things")
	cmd.Flags().BoolVar(&opts.ShowQuickEntry, "show-quick-entry", false, "show Quick Entry dialog instead of adding directly")
	cmd.Flags().BoolVar(&flagCompleted, "completed", false, "add it already completed, to log work done without a todo")
	cmd.Flags().BoolVar(&flagCanceled, "canceled", false, "add it already canceled")
	cmd.Flags().StringVar(&flagCompletedAt, "completed-at", "", "when it was finished: YYYY-MM-DD, YYYY-MM-DDTHH:MM, RFC3339 or yesterday (local; a day alone means 12:00)")
	addNoWaitFlag(cmd, &flagNoWait)
	cmd.Flags().StringVar(&flagFile, "file", "", "read the todo as a Markdown document from a file, or - for stdin")
	cmd.MarkFlagsMutuallyExclusive("completed", "canceled")
	cmd.MarkFlagsMutuallyExclusive("edit", "file")
	fields := []string{"notes", "when", "deadline", "tags", "checklist-items", "list", "list-id", "heading", "heading-id",
		"show-quick-entry", "completed", "canceled", "completed-at"}
	exclusiveWith(cmd, "edit", fields...)
	exclusiveWith(cmd, "file", fields...)

	return cmd
}

// addTodo checks the tags and list exist, opens the create, and unless
// noWait, waits for the new todo and prints it.
func addTodo(b *things.URLBuilder, title string, opts things.AddTodoOptions, items []things.ParsedChecklistItem, noWait bool) error {
	if flagDryRun {
		fmt.Fprintln(stdout, b.Redacted())
		return nil
	}
	db, err := getDB()
	if err != nil {
		if noWait {
			return b.Open()
		}
		return fmt.Errorf("%w\nPass --no-wait to write without confirming it", err)
	}
	if err := things.CheckNames(db, splitComma(opts.Tags), opts.List); err != nil {
		return err
	}
	if noWait {
		return b.Open()
	}
	return waitCreate(db, title, opens(b), things.AddChecks(opts, items, time.Now()))
}
