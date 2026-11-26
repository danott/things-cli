package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func newAuthCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Show where the auth token comes from",
		Long: `Show where the auth token comes from, without printing it.

Lookup order: --auth-token, THINGS_AUTH_TOKEN, the macOS Keychain (things auth
set), then the Things database, where Things keeps its own copy. Most setups
need no step at all.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Fprintln(stdout, things.AuthStatus())
			return nil
		},
	}

	cmd.AddCommand(newAuthSetCmd())
	cmd.AddCommand(newAuthDeleteCmd())

	return cmd
}

func newAuthSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set",
		Short: "Store auth token in macOS Keychain",
		Long: `Store the Things auth token in macOS Keychain. It wins over the copy in the
Things database, so only set one to override that.

Find your token in Things > Settings > General > Enable Things URLs > Manage.
On a terminal, typing is hidden; otherwise one line is read from stdin
(pbpaste | things auth set).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var token string
			if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
				fmt.Fprint(stdout, "Enter your Things auth token: ")
				b, err := term.ReadPassword(fd)
				fmt.Fprintln(stdout)
				if err != nil {
					return fmt.Errorf("read token: %w", err)
				}
				token = string(b)
			} else {
				line, err := bufio.NewReader(os.Stdin).ReadString('\n')
				if err != nil && line == "" {
					return fmt.Errorf("read token: %w", err)
				}
				token = line
			}
			token = strings.TrimSpace(token)
			if token == "" {
				return fmt.Errorf("token cannot be empty")
			}

			if err := things.KeychainSet(token); err != nil {
				return err
			}
			fmt.Fprintln(stdout, "Auth token stored in macOS Keychain.")
			return nil
		},
	}
}

func newAuthDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete",
		Short: "Remove the auth token from macOS Keychain",
		Long:  "Remove the stored auth token, so the one in the Things database is used.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := things.KeychainGet(); err != nil {
				fmt.Fprintln(stdout, "No auth token was stored in the macOS Keychain.")
				return nil
			}
			if err := things.KeychainDelete(); err != nil {
				return fmt.Errorf("remove the keychain token: %w", err)
			}
			fmt.Fprintln(stdout, "Removed the auth token from the macOS Keychain.")
			return nil
		},
	}
}
