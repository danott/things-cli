package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

// finishFlags are complete's and cancel's --note, --note-file and
// --completed-at, for todos and projects alike.
type finishFlags struct {
	note, noteFile, completedAt string
	readNote                    func() string // the note script read, once it has
}

// noteText is the note the script added, or "".
func (f *finishFlags) noteText() string {
	if f.readNote == nil {
		return ""
	}
	return strings.TrimSpace(f.readNote())
}

func (f *finishFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.note, "note", "", "add this paragraph to the notes: how it went")
	cmd.Flags().StringVar(&f.noteFile, "note-file", "", "read the note from a file, or - for stdin")
	cmd.Flags().StringVar(&f.completedAt, "completed-at", "", "when it was finished: YYYY-MM-DD, YYYY-MM-DDTHH:MM, RFC3339 or yesterday (local time; a day alone means 12:00)")
	cmd.MarkFlagsMutuallyExclusive("note", "note-file")
}

func (f *finishFlags) set() bool { return f.note != "" || f.noteFile != "" || f.completedAt != "" }

// script returns the AppleScript plain finishes run, or with any flag, one
// JXA script that sets the notes, the status and the date together.
func (f *finishFlags) script(status things.Status, id, currentNotes string, plain things.AppleScript,
	build func(string, things.FinishOptions) things.JXAScript) (things.Script, error) {
	if !f.set() {
		return plain, nil
	}
	opts := things.FinishOptions{Status: status}
	note := f.note
	f.readNote = func() string { return note }
	if f.noteFile != "" {
		var b []byte
		var err error
		if f.noteFile == "-" {
			b, err = io.ReadAll(os.Stdin)
		} else {
			b, err = os.ReadFile(f.noteFile)
		}
		if err != nil {
			return nil, fmt.Errorf("read note: %w", err)
		}
		note = string(b)
		f.readNote = func() string { return note }
	}
	if f.note != "" || f.noteFile != "" {
		if strings.TrimSpace(note) == "" {
			return nil, errors.New("the note is empty")
		}
		notes, _ := things.AppendedNotes(currentNotes, note)
		opts.Notes = &notes
	}
	if f.completedAt != "" {
		at, err := things.ParseCompletedAt(f.completedAt, time.Now())
		if err != nil {
			return nil, err
		}
		opts.At = &at
	}
	return build(id, opts), nil
}

func newFinishTodoCmd(use, short string, status things.Status, plain func(string) things.AppleScript) *cobra.Command {
	var f finishFlags
	var noWait bool
	cmd := &cobra.Command{
		Use:   use + " <title_or_id>",
		Short: short,
		Long: short + `.

--note adds a paragraph to the notes and --completed-at sets when it was
finished, so work ticked off late lands on the right day in the logbook. With
either, one JXA script sets the notes, the status and the date; on a todo
that's already finished, --completed-at only moves its date.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := getDB()
			if err != nil {
				return err
			}
			todo, err := db.GetTodo(args[0])
			if err != nil {
				return err
			}
			s, err := f.script(status, todo.ID, todo.Notes, plain(todo.ID), things.FinishTodo)
			if err != nil {
				return err
			}
			if flagDryRun || noWait {
				return runScript(s)
			}
			checks := []things.Check{things.StatusCheck(status)}
			if note := f.noteText(); note != "" {
				checks = append(checks, things.AppendedNotesCheck(note))
			}
			if f.completedAt != "" {
				if at, err := things.ParseCompletedAt(f.completedAt, time.Now()); err == nil {
					checks = append(checks, things.CompletionDayCheck(at))
				}
			}
			return waitUpdate(db, todo.ID, s.Run, checks)
		},
	}
	f.register(cmd)
	addNoWaitFlag(cmd, &noWait)
	return cmd
}

func newFinishProjectCmd(use, short string, status things.Status, plain func(string) things.AppleScript) *cobra.Command {
	var f finishFlags
	cmd := &cobra.Command{
		Use:   use + " <title_or_id>",
		Short: short,
		Long: short + `.

--note adds a paragraph to the project's notes and --completed-at sets when it
was finished. With either, one JXA script sets the notes, the status and the
date.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := getDB()
			if err != nil {
				return err
			}
			p, err := db.GetProject(args[0])
			if err != nil {
				return err
			}
			s, err := f.script(status, p.ID, p.Notes, plain(p.ID), things.FinishProject)
			if err != nil {
				return err
			}
			return runScript(s)
		},
	}
	f.register(cmd)
	return cmd
}
