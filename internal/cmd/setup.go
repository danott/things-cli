package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

func newSetupCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Connect an agent: install the skill and register the MCP server",
	}
	cmd.AddCommand(newSetupClaudeCmd())
	return cmd
}

func newSetupClaudeCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "claude",
		Short: "Install the skill and register `things mcp` with Claude Code",
		Long: `Install the things skill into ~/.claude/skills and register this binary's MCP
server with Claude Code for every project:

  claude mcp add --scope user things -- <this binary> mcp

A things server that's already registered is left as it is. Run it again
after an upgrade to refresh the skill.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := installSkill("", dryRun)
			if err != nil {
				return err
			}
			if dryRun {
				fmt.Fprintf(stdout, "would install the %s skill to %s\n", skillName, target)
			} else {
				fmt.Fprintf(stdout, "installed the %s skill to %s\n", skillName, target)
			}

			claude, err := exec.LookPath("claude")
			if err != nil {
				return errors.New("claude isn't on PATH; install Claude Code, then run things setup claude again")
			}
			if exec.Command(claude, "mcp", "get", "things").Run() == nil {
				fmt.Fprintln(stdout, "Claude Code already has a things MCP server; left it as it is. claude mcp get things shows its command;\nto point it at this binary, run claude mcp remove things --scope user, then things setup claude again")
				return nil
			}
			bin, err := stableExecutable()
			if err != nil {
				return err
			}
			add := []string{"mcp", "add", "--scope", "user", "things", "--", bin, "mcp"}
			if dryRun {
				fmt.Fprintf(stdout, "would run: claude %s\n", strings.Join(add, " "))
				return nil
			}
			c := exec.Command(claude, add...)
			c.Stdout, c.Stderr = stdout, stderr
			if err := c.Run(); err != nil {
				return fmt.Errorf("claude mcp add: %w", err)
			}
			fmt.Fprintf(stdout, "registered %s mcp with Claude Code as things\n", bin)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "say what would be installed and registered without doing it")
	return cmd
}

// stableExecutable is the path to register: the `things` on PATH when it
// is this binary, such as Homebrew's /opt/homebrew/bin/things, which stays
// put across upgrades, and this binary's own path otherwise.
func stableExecutable() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if onPath, err := exec.LookPath("things"); err == nil {
		a, errA := os.Stat(onPath)
		b, errB := os.Stat(self)
		if errA == nil && errB == nil && os.SameFile(a, b) {
			return onPath, nil
		}
	}
	return self, nil
}
