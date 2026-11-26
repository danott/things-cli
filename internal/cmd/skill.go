package cmd

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/danott/things-cli/skills"
	"github.com/spf13/cobra"
)

// skillName is the shipped skill, a directory in skills.FS.
const skillName = "things"

func newSkillCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Install the agent skill that teaches the CLI and MCP tools",
		Long: `The things skill teaches an agent the todo document, the MCP tools and the
CLI. It ships inside this binary, so it always matches the installed version;
run install again after an upgrade.`,
	}
	cmd.AddCommand(newSkillInstallCmd(), newSkillShowCmd())
	return cmd
}

func newSkillInstallCmd() *cobra.Command {
	var dir string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Write the skill into Claude Code's skills folder, or --dir",
		Long: `Write the things skill to ~/.claude/skills/things (under $CLAUDE_CONFIG_DIR
when it's set), replacing an earlier copy. For another agent, pass the folder
it loads skills from with --dir; the skill goes in a things folder inside it.`,
		Example: `  things skill install
  things skill install --dir ~/.agents/skills`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := installSkill(dir, dryRun)
			if err != nil {
				return err
			}
			if dryRun {
				fmt.Fprintf(stdout, "would install the %s skill to %s\n", skillName, target)
			} else {
				fmt.Fprintf(stdout, "installed the %s skill to %s\n", skillName, target)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "the folder an agent loads skills from (default ~/.claude/skills)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "say where the skill would go without writing it")
	return cmd
}

func newSkillShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Print the skill's SKILL.md",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			b, err := fs.ReadFile(skills.FS, skillName+"/SKILL.md")
			if err != nil {
				return err
			}
			_, err = stdout.Write(b)
			return err
		},
	}
}

// claudeSkillsDir is where Claude Code loads user skills from.
func claudeSkillsDir() (string, error) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "skills"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "skills"), nil
}

// installSkill writes the shipped skill into dir/things, or into Claude
// Code's skills folder when dir is empty, and returns that path. A file
// left from an earlier version stays unless this version replaces it.
func installSkill(dir string, dryRun bool) (string, error) {
	if dir == "" {
		var err error
		if dir, err = claudeSkillsDir(); err != nil {
			return "", err
		}
	}
	target, err := filepath.Abs(filepath.Join(dir, skillName))
	if err != nil {
		return "", err
	}
	if dryRun {
		return target, nil
	}
	if fi, err := os.Lstat(target); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s is a symlink; remove it, then install again", target)
	}
	sub, err := fs.Sub(skills.FS, skillName)
	if err != nil {
		return "", err
	}
	err = fs.WalkDir(sub, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dest := filepath.Join(target, path)
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		b, err := fs.ReadFile(sub, path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, b, 0o644)
	})
	return target, err
}
