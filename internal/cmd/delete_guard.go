package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

// Deletes that can't be undone (a tag, an area) or that empty something
// say what they'd remove and need --yes. Without it they print the summary
// and exit 1, so an agent's first try fails safely; with --dry-run they
// print the summary and the script and exit 0.

// runDelete is how a confirmed delete runs; tests swap it so they never
// call osascript.
var runDelete = func(s things.Script) error { return s.Run() }

var errNeedsYes = errors.New("nothing was deleted: run again with --yes to delete")

// guardDelete prints summary and, by yes and dryRun, refuses, previews or
// runs script.
func guardDelete(w io.Writer, summary string, script things.Script, yes, dryRun bool) error {
	fmt.Fprintln(w, summary)
	switch {
	case dryRun:
		fmt.Fprintln(w, script)
		return nil
	case !yes:
		return errNeedsYes
	}
	return runDelete(script)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// tagSummary says what deleting a tag touches.
func tagSummary(name string, u things.Usage) string {
	var parts []string
	todos := u.OpenTodos + u.FinishedTodos
	parts = append(parts, fmt.Sprintf("%s (%d open, %d completed or canceled)", plural(todos, "todo", "todos"), u.OpenTodos, u.FinishedTodos))
	parts = append(parts, plural(u.Projects, "project", "projects"), plural(u.Areas, "area", "areas"))
	s := fmt.Sprintf("Deleting tag %q takes it off %s.", name, strings.Join(parts, ", "))
	if u.ChildTags > 0 {
		s += fmt.Sprintf(" It has %s.", plural(u.ChildTags, "child tag", "child tags"))
	}
	return s + "\nA deleted tag can't be restored."
}

// areaSummary says what deleting an area moves to the Trash.
func areaSummary(name string, u things.Usage) string {
	todos := u.OpenTodos + u.FinishedTodos
	return fmt.Sprintf("Deleting area %q moves %s and %s (%d completed or canceled) to the Trash.\nThe area itself can't be restored.",
		name, plural(u.Projects, "project", "projects"), plural(todos, "todo", "todos"), u.FinishedTodos)
}

func newTagDeleteCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <name_or_id>",
		Short: "Delete a tag (needs --yes)",
		Long:  "Delete a tag. It says what carries the tag and deletes nothing unless --yes is given; a deleted tag can't be restored.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := getDB()
			if err != nil {
				return err
			}
			tag, err := db.ResolveTag(args[0])
			if err != nil {
				return err
			}
			u, err := db.TagUsage(tag.ID)
			if err != nil {
				return err
			}
			return guardDelete(os.Stdout, tagSummary(tag.Name, u), things.DeleteTag(tag.ID), yes, flagDryRun)
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "delete it")
	return cmd
}

func newAreaDeleteCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <name_or_id>",
		Short: "Delete an area (needs --yes)",
		Long:  "Delete an area, moving everything in it to the Trash. It says what would go and deletes nothing unless --yes is given.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := getDB()
			if err != nil {
				return err
			}
			area, err := db.ResolveArea(args[0])
			if err != nil {
				return err
			}
			u, err := db.AreaUsage(area.ID)
			if err != nil {
				return err
			}
			return guardDelete(os.Stdout, areaSummary(area.Name, u), things.DeleteArea(area.ID), yes, flagDryRun)
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "delete it")
	return cmd
}
