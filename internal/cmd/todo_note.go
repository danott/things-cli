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

func newTodoNoteCmd() *cobra.Command {
	var authToken string
	cmd := &cobra.Command{
		Use:   "note <title_or_id> <text|->",
		Short: "Append a paragraph to a todo's notes",
		Long: `Append text to a todo's notes as its own paragraph, after a blank line,
as MCP append_note does. Works on open, completed and canceled todos, and
keeps a finished todo's status and completion date.

Pass - to read the text from stdin. Requires an auth token.`,
		Example: `  things todo note <id> "How it went: shipped, import was slow"
  git log -1 --format=%B | things todo note <id> -`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			text := args[1]
			if text == "-" {
				b, err := io.ReadAll(os.Stdin)
				if err != nil {
					return fmt.Errorf("read stdin: %w", err)
				}
				text = string(b)
			}
			if strings.TrimSpace(text) == "" {
				return errors.New("nothing to append")
			}
			token, err := things.ResolveAuthToken(authToken)
			if err != nil {
				return err
			}
			db, err := getDB()
			if err != nil {
				return err
			}
			todo, err := db.GetTodo(args[0])
			if err != nil {
				return err
			}
			_, appendValue := things.AppendedNotes(todo.Notes, text)
			b := things.UpdateTodo(todo.ID, token, things.UpdateTodoOptions{AppendNotes: appendValue})
			if flagDryRun {
				fmt.Fprintln(stdout, b.Redacted())
				return nil
			}
			return b.Open()
		},
	}
	cmd.Flags().StringVar(&authToken, "auth-token", "", "Things auth token (overrides env/keychain)")
	return cmd
}
