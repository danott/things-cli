package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/danott/things-cli/internal/output"
	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

// Writes go through the URL scheme or AppleScript, which say nothing about
// whether Things applied them. By default each write command waits until
// the database shows it, prints the todo, and fails naming what didn't
// apply. --no-wait opens the write and returns, as before.

func addNoWaitFlag(cmd *cobra.Command, v *bool) {
	cmd.Flags().BoolVar(v, "no-wait", false, "open the write and return, without waiting for Things to show it")
}

// waitDB opens the database for a write that will wait, before anything is
// written, so a missing database can't turn a write into a blind one.
func waitDB() (*things.DB, error) {
	db, err := getDB()
	if err != nil {
		return nil, fmt.Errorf("%w\nPass --no-wait to write without confirming it", err)
	}
	return db, nil
}

func applier(db *things.DB) things.Applier {
	timeout := 5 * time.Second
	if !thingsRunning() {
		// open -g launches Things; give it time to start before the
		// write could show.
		timeout = 30 * time.Second
	}
	return things.Applier{Store: db, Timeout: timeout, Interval: 100 * time.Millisecond}
}

func thingsRunning() bool {
	return exec.Command("pgrep", "-x", "Things3").Run() == nil
}

// opens returns a write that opens each URL in order.
func opens(urls ...*things.URLBuilder) func() error {
	return func() error {
		for _, u := range urls {
			if err := u.Open(); err != nil {
				return err
			}
		}
		return nil
	}
}

func waitUpdate(db *things.DB, id string, write func() error, checks []things.Check) error {
	t, note, err := applier(db).Update(context.Background(), id, write, checks)
	if err != nil {
		return err
	}
	return reportTodo(t, note)
}

func waitCreate(db *things.DB, title string, write func() error, checks []things.Check) error {
	t, note, err := applier(db).Create(context.Background(), title, write, checks)
	if err != nil {
		return err
	}
	return reportTodo(t, note)
}

// reportTodo prints the todo as Things now has it: `<id>  <title>`, or the
// whole todo with --json or --md.
func reportTodo(t *things.Todo, note string) error {
	if note != "" {
		fmt.Fprintln(os.Stderr, note)
	}
	switch {
	case flagJSON:
		return output.PrintTodoJSON(os.Stdout, t)
	case flagMarkdown:
		output.PrintTodo(os.Stdout, t)
	default:
		fmt.Printf("%s  %s\n", t.ID, t.Name)
	}
	return nil
}

func splitComma(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
