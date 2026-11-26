package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newTodoMoveCmd() *cobra.Command {
	var to, heading, authToken string
	var noWait bool
	cmd := &cobra.Command{
		Use:   "move <title_or_id>",
		Short: "Move a todo to the Inbox, or to a project or area",
		Long: `Move a todo, as the GUI's Move does. --to Inbox runs AppleScript, since the URL
scheme can't move to the Inbox; --to a project or area (name or id) uses the
update URL and needs the auth token. --heading puts it under a heading of
that project.`,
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
			if strings.EqualFold(to, "inbox") {
				if heading != "" {
					return fmt.Errorf("the Inbox has no headings")
				}
				s := things.MoveTodoToInbox(todo.ID)
				if flagDryRun || noWait {
					return runScript(s)
				}
				return waitUpdate(db, todo.ID, s.Run, []things.Check{things.InboxCheck()})
			}
			var listID string
			if p, err := db.GetProject(to); err == nil {
				listID = p.ID
			} else if a, err := db.ResolveArea(to); err == nil {
				listID = a.ID
			} else {
				return fmt.Errorf("no project or area named %q", to)
			}
			token, err := things.ResolveAuthToken(authToken)
			if err != nil {
				return err
			}
			o := things.UpdateTodoOptions{ListID: listID, Heading: heading}
			b := things.UpdateTodo(todo.ID, token, o)
			if flagDryRun {
				fmt.Fprintln(stdout, b.Redacted())
				return nil
			}
			if noWait {
				return b.Open()
			}
			return waitUpdate(db, todo.ID, opens(b), things.UpdateChecks(o, time.Now()))
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "Inbox, or a project or area (name or id)")
	cmd.Flags().StringVar(&heading, "heading", "", "a heading within the project")
	cmd.Flags().StringVar(&authToken, "auth-token", "", "Things auth token (overrides env/keychain)")
	addNoWaitFlag(cmd, &noWait)
	cmd.MarkFlagRequired("to")
	return cmd
}
