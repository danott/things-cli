package cmd

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func eachCommand(c *cobra.Command, f func(*cobra.Command)) {
	f(c)
	for _, sub := range c.Commands() {
		if sub.Name() == "help" || sub.Name() == "completion" {
			continue // cobra's own
		}
		eachCommand(sub, f)
	}
}

func TestEveryRunnableCommandChecksItsArgs(t *testing.T) {
	eachCommand(NewRootCmd("test"), func(c *cobra.Command) {
		if c.Runnable() && c.Args == nil {
			t.Errorf("%q sets no Args, so stray arguments are ignored", c.CommandPath())
		}
	})
}

func TestGroupsRejectUnknownSubcommands(t *testing.T) {
	root := NewRootCmd("test")
	eachCommand(root, func(c *cobra.Command) {
		if c == root || !c.HasSubCommands() {
			return
		}
		r := NewRootCmd("test")
		r.SetArgs(append(strings.Fields(strings.TrimPrefix(c.CommandPath(), "things ")), "bogus"))
		r.SetOut(&strings.Builder{})
		err := r.Execute()
		if err == nil || !strings.Contains(err.Error(), `unknown command "bogus"`) {
			t.Errorf("%s bogus = %v", c.CommandPath(), err)
		}
	})
}

func TestFlagsLiveWhereTheyWork(t *testing.T) {
	root := NewRootCmd("test")
	for _, f := range []string{"json", "md", "dry-run"} {
		if root.PersistentFlags().Lookup(f) != nil {
			t.Errorf("--%s is global", f)
		}
	}
	for _, args := range [][]string{
		{"version", "--json"},
		{"today", "--morning", "--evening"},
		{"today", "--json", "--md"},
		{"logbook", "--all", "--limit", "5"},
		{"json", "--file", "a", "--data", "b"},
		{"logbook", "last-week", "extra"},
		{"project", "list", "extra"},
	} {
		r := NewRootCmd("test")
		r.SetArgs(args)
		r.SetOut(&strings.Builder{})
		r.SetErr(&strings.Builder{})
		if err := r.Execute(); err == nil {
			t.Errorf("%v succeeded", args)
		}
	}
}
