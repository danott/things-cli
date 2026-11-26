package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

const defaultLogbookLimit = 50

var views = []string{"inbox", "today", "upcoming", "anytime", "someday", "logbook", "trash", "tomorrow", "deadlines", "repeating"}

func newViewCmd(name string) *cobra.Command {
	var flagGUI bool
	var flagVerbose bool

	// View-specific flags
	var flagMorning, flagEvening bool
	var flagLimit, flagOffset int
	var flagAll bool
	var flagSince, flagUntil string
	var flagProject, flagArea, flagTag, flagStatus string
	var flagIncludeCompleted bool
	var flagEmpty, flagYes bool

	cmd := &cobra.Command{
		Use:   name,
		Short: fmt.Sprintf("Show todos in %s", name),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var horizon string
			if len(args) == 1 {
				horizon = args[0]
				for _, f := range []string{"since", "until", "gui"} {
					if cmd.Flags().Changed(f) {
						return fmt.Errorf("a horizon (%s) can't be combined with --%s", horizon, f)
					}
				}
			}

			if name == "trash" && flagEmpty {
				db, err := getDB()
				if err != nil {
					return err
				}
				n, err := db.TrashCount()
				if err != nil {
					return err
				}
				summary := fmt.Sprintf("Emptying the Trash permanently deletes %s; it can't be undone.", plural(n, "item", "items"))
				return guardDelete(stdout, summary, things.EmptyTrashScript, flagYes, flagDryRun)
			}
			if err := dryRunNeedsGUI(flagGUI || flagEmpty); err != nil {
				return err
			}
			if flagGUI && name == "trash" {
				return runScript(things.ShowTrashScript)
			}
			if flagGUI {
				showID, err := output.ViewNameToShowID(name)
				if err != nil {
					return err
				}
				b := things.ShowItem(showID)
				if flagDryRun {
					fmt.Fprintln(stdout, b.Redacted())
					return nil
				}
				return b.OpenForeground()
			}

			db, err := getDB()
			if err != nil {
				return err
			}

			var todos []things.Todo
			var horizonLabel, horizonDays string
			listOpts := output.ListOptions{
				Verbose:       flagVerbose,
				EveningHeader: name == "today" && !flagMorning && !flagEvening,
				ByDay:         name == "upcoming",
				ByParent:      name == "anytime" || name == "someday",
			}

			switch {
			case name == "logbook":
				opts, parseErr := buildLogbookOptions(flagLimit, flagOffset, flagSince, flagUntil)
				if parseErr != nil {
					return parseErr
				}
				if err := scopeLogbook(db, &opts, flagProject, flagArea, flagTag, flagStatus); err != nil {
					return err
				}
				if horizon != "" {
					start, end, label, err := things.ResolveHorizon(horizon, time.Now(), things.FirstWeekday())
					if err != nil {
						return err
					}
					opts.Since, opts.Until = &start, &end
					horizonLabel = label
					horizonDays = start.Format("2006-01-02") + " – " + things.LastDay(end).Format("2006-01-02")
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
				todos, err = db.ListLogbook(opts)
				if err == nil && capped && len(todos) > defaultLogbookLimit {
					todos = todos[:defaultLogbookLimit]
					fmt.Fprintf(stderr, "logbook: showing the newest %d; pass --all, --limit or --since for more\n", defaultLogbookLimit)
				}
			default:
				q := things.TodoQuery{View: name, IncludeCompleted: flagIncludeCompleted}
				if name == "today" && db.GroupTodayByParent() {
					q.GroupToday = true
					listOpts.ByParent = true
				}
				switch {
				case name == "today" && flagMorning:
					q.View = "today-morning"
				case name == "today" && flagEvening:
					q.View = "today-evening"
				}
				if err := resolveTagQuery(db, &q, flagTag); err != nil {
					return err
				}
				todos, err = db.Todos(q)
			}

			if err != nil {
				return err
			}

			if flagJSON {
				return output.PrintTodosJSON(stdout, todos)
			}
			if flagMarkdown && name == "logbook" && flagVerbose {
				return fmt.Errorf("--md -v: the logbook's Markdown has no ids; use --json for them")
			}
			if flagMarkdown && name == "logbook" {
				output.PrintLogbookMarkdown(stdout, todos)
				return nil
			}
			if flagMarkdown {
				output.PrintTodosMarkdown(stdout, todos, listOpts)
				return nil
			}

			if horizonLabel != "" {
				if len(todos) == 0 {
					fmt.Fprintf(stdout, "Nothing in the logbook for %s (%s).\n", strings.ToLower(horizonLabel[:1])+horizonLabel[1:], horizonDays)
					return nil
				}
				fmt.Fprintf(stdout, "%s: %s\n\n", horizonLabel, horizonDays)
			}
			if len(todos) == 0 {
				fmt.Fprintf(stderr, "No todos in %s.\n", guiName(name))
				return nil
			}
			if name == "logbook" {
				output.PrintLogbookText(stdout, todos, flagVerbose)
				return nil
			}
			output.PrintTodosText(stdout, todos, listOpts)
			return nil
		},
	}

	cmd.Flags().BoolVarP(&flagVerbose, "verbose", "v", false, "show todo IDs")
	cmd.Flags().BoolVar(&flagGUI, "gui", false, "navigate to the view in Things.app")

	switch name {
	case "inbox", "today", "upcoming", "anytime", "someday", "tomorrow", "deadlines", "repeating":
		cmd.Flags().StringVar(&flagTag, "tag", "", "only todos with this tag (title or id)")
		cmd.Flags().BoolVar(&flagIncludeCompleted, "include-completed", false, "also todos completed or canceled since Things last logged")
	}

	if name == "trash" {
		cmd.Flags().BoolVar(&flagEmpty, "empty", false, "permanently delete everything in the Trash (needs --yes)")
		cmd.Flags().BoolVar(&flagYes, "yes", false, "with --empty, really empty it")
	}

	if name == "today" {
		cmd.Flags().BoolVar(&flagMorning, "morning", false, "show morning items only")
		cmd.Flags().BoolVar(&flagEvening, "evening", false, "show evening items only")
		cmd.MarkFlagsMutuallyExclusive("morning", "evening")
	}

	if name == "logbook" {
		cmd.Use = "logbook [horizon]"
		cmd.Args = cobra.MaximumNArgs(1)
		cmd.Long = "Show finished todos, newest first.\n\nA horizon picks whole local days: " + things.HorizonForms +
			".\nWeeks start on the day your calendar does. --since and --until take the same horizons."
		cmd.Flags().IntVar(&flagLimit, "limit", 0, "max results (default: 50)")
		cmd.Flags().IntVar(&flagOffset, "offset", 0, "skip first N results")
		cmd.Flags().BoolVar(&flagAll, "all", false, "every result")
		cmd.MarkFlagsMutuallyExclusive("all", "limit")
		cmd.Flags().StringVar(&flagProject, "project", "", "only this project's todos (title or id), and the project itself")
		cmd.Flags().StringVar(&flagArea, "area", "", "only this area's todos and projects, including todos in its projects (title or id)")
		cmd.Flags().StringVar(&flagTag, "tag", "", "only items with this tag (title or id)")
		cmd.Flags().StringVar(&flagStatus, "status", "", "only completed or canceled items")
		cmd.Flags().StringVar(&flagSince, "since", "", "finished on or after this day or the start of this horizon; a range returns everything in it")
		cmd.Flags().StringVar(&flagUntil, "until", "", "finished on or before this day or the end of this horizon; a range returns everything in it")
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
	from, to, err := things.ParseLogbookRange(since, until, time.Now(), things.FirstWeekday())
	if err != nil {
		return opts, err
	}
	opts.Since, opts.Until = from, to
	return opts, nil
}

// scopeLogbook resolves --project, --area and --tag to ids, so an unknown
// name is an error rather than an empty logbook, and reads --status.
func scopeLogbook(db *things.DB, opts *things.LogbookOptions, project, area, tag, status string) error {
	if project != "" {
		p, err := db.GetProject(project)
		if err != nil {
			return err
		}
		opts.ProjectID = p.ID
	}
	if area != "" {
		a, err := db.ResolveArea(area)
		if err != nil {
			return err
		}
		opts.AreaID = a.ID
	}
	if tag != "" {
		t, err := db.ResolveTag(tag)
		if err != nil {
			return err
		}
		opts.TagID = t.ID
	}
	switch status {
	case "":
	case "completed":
		opts.Status = things.StatusPtr(things.StatusCompleted)
	case "canceled", "cancelled":
		opts.Status = things.StatusPtr(things.StatusCanceled)
	default:
		return fmt.Errorf("--status must be completed or canceled, not %q", status)
	}
	return nil
}

// guiName is a view's name as Things shows it.
func guiName(view string) string {
	if view == "" {
		return view
	}
	return strings.ToUpper(view[:1]) + view[1:]
}
