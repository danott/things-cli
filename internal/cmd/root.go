package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

var (
	flagDryRun   bool
	flagJSON     bool
	flagMarkdown bool
)

// Shared database connection, opened lazily on first read command.
var db *things.DB

// openDB opens the Things database; tests point it at a fixture.
var openDB = things.OpenDB

// stdout and stderr are the running command's writers, so tests can
// capture what a command prints.
var stdout, stderr io.Writer = io.Discard, io.Discard

func getDB() (*things.DB, error) {
	if db != nil {
		return db, nil
	}
	var err error
	db, err = openDB()
	return db, err
}

func NewRootCmd(version string) *cobra.Command {
	cobra.EnableCommandSorting = false

	cmd := &cobra.Command{
		Use:           "things",
		Version:       version,
		Short:         "CLI for Things 3",
		Long:          "A command-line interface for Cultured Code's Things 3 task manager.",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs, // RunE names an unknown command
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("unknown command %q", args[0])
			}
			return cmd.Help()
		},
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			stdout, stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()
		},
		PersistentPostRun: func(cmd *cobra.Command, args []string) {
			if db != nil {
				db.Close()
				db = nil
			}
		},
	}

	cmd.AddGroup(&cobra.Group{ID: "views", Title: "Views:"})
	cmd.AddGroup(&cobra.Group{ID: "manage", Title: "Commands:"})

	addCmd := func(c *cobra.Command, groupID string) {
		c.GroupID = groupID
		cmd.AddCommand(c)
	}

	for _, view := range views {
		addCmd(newViewCmd(view), "views")
	}
	addCmd(newFindCmd(), "manage")
	addCmd(newTodoCmd(), "manage")
	addCmd(newProjectCmd(), "manage")
	addCmd(newAreaCmd(), "manage")
	addCmd(newTagCmd(), "manage")
	addCmd(newLogCompletedCmd(), "manage")
	addCmd(newJSONCmd(), "manage")
	addCmd(newAuthCmd(), "manage")
	addCmd(newMCPCmd(version), "manage")
	addCmd(newSkillCmd(), "manage")
	addCmd(newSetupCmd(), "manage")
	addCmd(newVersionCmd(version), "manage")

	wireFlags(cmd)
	return cmd
}

// Each flag lives only on the commands that use it, so a flag a command
// would ignore is an unknown-flag error instead.
var (
	// outputCmds print todos, projects, areas or tags: --json and --md.
	outputCmds = []string{"inbox", "today", "upcoming", "anytime", "someday", "logbook", "trash", "tomorrow", "deadlines", "repeating",
		"find", "todo list", "todo show", "project list", "project show", "area list", "area show", "tag list",
		// write commands that print the todo once Things shows it
		"todo add", "todo update", "todo duplicate", "todo complete", "todo cancel", "todo incomplete", "todo move"}
	// dryRunCmds write, or open Things with --gui: --dry-run.
	dryRunCmds = []string{"inbox", "today", "upcoming", "anytime", "someday", "logbook", "trash", "tomorrow", "deadlines", "repeating",
		"todo show", "project show", "area show", "find",
		"todo add", "todo update", "todo note", "todo move", "todo complete", "todo cancel", "todo incomplete",
		"todo delete", "todo duplicate", "project add", "project update", "project complete", "project cancel",
		"project delete", "project incomplete", "project duplicate", "area add", "area rename", "area delete", "tag add", "tag rename", "tag delete",
		"json", "log-completed"}
)

func wireFlags(root *cobra.Command) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		path := strings.TrimPrefix(strings.TrimPrefix(c.CommandPath(), root.Name()), " ")
		if slices.Contains(outputCmds, path) {
			c.Flags().BoolVar(&flagJSON, "json", false, "output as JSON")
			c.Flags().BoolVar(&flagMarkdown, "md", false, "output as Markdown")
			c.MarkFlagsMutuallyExclusive("json", "md")
		}
		if slices.Contains(dryRunCmds, path) {
			help := "print the URL or script without running it (the auth token shows as REDACTED)"
			if c.Flags().Lookup("gui") != nil {
				help = "with --gui, print the URL or script without opening Things"
			}
			c.Flags().BoolVar(&flagDryRun, "dry-run", false, help)
		}
		if c != root && c.HasSubCommands() && c.RunE == nil && c.Run == nil {
			c.Args = cobra.ArbitraryArgs
			c.RunE = groupRunE
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

// groupRunE runs a command group such as `things todo`: help with no
// arguments, an error for an unknown subcommand.
func groupRunE(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return cmd.Help()
	}
	msg := fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath())
	if s := cmd.SuggestionsFor(args[0]); len(s) > 0 {
		msg += "\n\nDid you mean this?\n\t" + strings.Join(s, "\n\t")
	}
	return errors.New(msg)
}

// dryRunNeedsGUI refuses --dry-run on a read, where it would do nothing.
func dryRunNeedsGUI(gui bool) error {
	if flagDryRun && !gui {
		return errors.New("--dry-run only applies with --gui here; reads change nothing")
	}
	return nil
}

func Execute(version string) {
	cmd := NewRootCmd(resolveVersion(version))
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(cmd.ErrOrStderr(), err)
		os.Exit(1)
	}
}

// runScript prints s under --dry-run, exactly as osascript would get it,
// and runs it otherwise.
func runScript(s things.Script) error {
	if flagDryRun {
		fmt.Fprintln(stdout, s)
		return nil
	}
	return s.Run()
}

// resolveVersion returns version, or when it is the "dev" default, the
// module version Go stamps into the build (a pseudo-version such as
// v0.0.0-20261122194507-0d8f950ce8cd+dirty).
func resolveVersion(version string) string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
	}
	return version
}

// resolveTodo returns the id of the todo a title or id names, refusing an
// unknown or ambiguous title.
func resolveTodo(titleOrID string) (string, error) {
	db, err := getDB()
	if err != nil {
		return "", err
	}
	t, err := db.GetTodo(titleOrID)
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

// resolveProject returns the id of the live project a title or id names.
func resolveProject(titleOrID string) (string, error) {
	db, err := getDB()
	if err != nil {
		return "", err
	}
	p, err := db.GetProject(titleOrID)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}

// clearEmptyFlags sends key= for each named flag given as "", which the
// update command reads as "clear it" (--deadline "" removes the deadline).
func clearEmptyFlags(cmd *cobra.Command, b *things.URLBuilder, names ...string) (cleared []string) {
	for _, name := range names {
		if cmd.Flags().Changed(name) && cmd.Flags().Lookup(name).Value.String() == "" {
			b.Clear(name)
			cleared = append(cleared, name)
		}
	}
	return cleared
}

// resolveTagQuery sets q.TagID from a tag title or id, if one is given.
func resolveTagQuery(db *things.DB, q *things.TodoQuery, tag string) error {
	if tag == "" {
		return nil
	}
	t, err := db.ResolveTag(tag)
	if err != nil {
		return err
	}
	q.TagID = t.ID
	return nil
}
