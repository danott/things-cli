package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

const defaultLogbookLimit = 50

var views = []string{"inbox", "today", "upcoming", "anytime", "someday", "logbook", "trash"}

func newViewCmd(name string) *cobra.Command {
	var flagGUI bool
	var flagVerbose bool

	// View-specific flags
	var flagMorning, flagEvening bool
	var flagLimit, flagOffset int
	var flagAll bool
	var flagSince, flagUntil string

	cmd := &cobra.Command{
		Use:   name,
		Short: fmt.Sprintf("Show todos in %s", name),
		RunE: func(cmd *cobra.Command, args []string) error {
			if flagGUI {
				showID, err := output.ViewNameToShowID(name)
				if err != nil {
					return err
				}
				b := things.ShowList(showID)
				if flagDryRun {
					fmt.Println(b.Redacted())
					return nil
				}
				return b.OpenForeground()
			}

			db, err := getDB()
			if err != nil {
				return err
			}

			var todos []things.Todo

			switch {
			case name == "logbook":
				opts, parseErr := buildLogbookOptions(flagLimit, flagOffset, flagSince, flagUntil)
				if parseErr != nil {
					return parseErr
				}
				limitGiven := cmd.Flags().Changed("limit")
				capped := false
				switch {
				case flagAll:
					opts.Limit = -1
				case limitGiven:
					// An explicit --limit is followed as given.
				case opts.Since != nil || opts.Until != nil:
					// A range returns everything in it.
					opts.Limit = -1
				default:
					// A bare logbook shows the newest 50; ask for one
					// more to know whether to say there are others.
					opts.Limit = defaultLogbookLimit + 1
					capped = true
				}
				// Markdown is Logbook's export format, which carries
				// finished projects and checklists too.
				opts.IncludeProjects = flagMarkdown && !flagJSON
				todos, err = db.ListLogbook(opts)
				if err == nil && capped && len(todos) > defaultLogbookLimit {
					todos = todos[:defaultLogbookLimit]
					fmt.Fprintf(os.Stderr, "logbook: showing the newest %d; pass --all, --limit or --since for more\n", defaultLogbookLimit)
				}
			case name == "today" && flagMorning:
				todos, err = db.ListTodos("today-morning")
			case name == "today" && flagEvening:
				todos, err = db.ListTodos("today-evening")
			default:
				todos, err = db.ListTodos(name)
			}

			if err != nil {
				return err
			}

			if flagJSON {
				return output.PrintTodosJSON(os.Stdout, todos)
			}
			if flagMarkdown && name == "logbook" {
				output.PrintLogbookMarkdown(os.Stdout, todos)
				return nil
			}
			if flagMarkdown {
				output.PrintTodosMarkdown(os.Stdout, todos)
				return nil
			}

			if len(todos) == 0 {
				fmt.Printf("No todos in %s.\n", name)
				return nil
			}
			output.PrintTodosText(os.Stdout, todos, flagVerbose)
			return nil
		},
	}

	cmd.Flags().BoolVarP(&flagVerbose, "verbose", "v", false, "show todo IDs")
	cmd.Flags().BoolVar(&flagGUI, "gui", false, "navigate to the view in Things.app")

	if name == "today" {
		cmd.Flags().BoolVar(&flagMorning, "morning", false, "show morning items only")
		cmd.Flags().BoolVar(&flagEvening, "evening", false, "show evening items only")
	}

	if name == "logbook" {
		cmd.Flags().IntVar(&flagLimit, "limit", 0, "max results (default: 50)")
		cmd.Flags().IntVar(&flagOffset, "offset", 0, "skip first N results")
		cmd.Flags().BoolVar(&flagAll, "all", false, "every result, ignoring --limit")
		cmd.Flags().StringVar(&flagSince, "since", "", "finished on or after this day (YYYY-MM-DD); a range returns everything in it")
		cmd.Flags().StringVar(&flagUntil, "until", "", "finished on or before this day (YYYY-MM-DD); a range returns everything in it")
	}

	return cmd
}

func buildLogbookOptions(limit, offset int, since, until string) (things.LogbookOptions, error) {
	opts := things.LogbookOptions{
		Limit:  limit,
		Offset: offset,
	}
	if limit < 0 {
		return opts, fmt.Errorf("--limit must not be negative")
	}
	if offset < 0 {
		return opts, fmt.Errorf("--offset must not be negative")
	}
	from, to, err := things.ParseLogbookRange(since, until, time.Local)
	if err != nil {
		return opts, err
	}
	opts.Since, opts.Until = from, to
	return opts, nil
}
