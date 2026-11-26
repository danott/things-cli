package cmd

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestSkillInstallWritesTheSkill(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	out, err := h.run("skill", "install", "--dir", dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "things", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(got), "---\nname: things\n") {
		t.Errorf("SKILL.md starts %q", string(got)[:min(40, len(got))])
	}
	if !strings.Contains(out, filepath.Join(dir, "things")) {
		t.Errorf("out = %q, want the path", out)
	}

	// Again, over the first copy.
	if _, err := h.run("skill", "install", "--dir", dir); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
}

func TestSkillInstallDefaultsToClaudeConfigDir(t *testing.T) {
	h := newHarness(t)
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	if _, err := h.run("skill", "install"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cfg, "skills", "things", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestSkillInstallDryRunWritesNothing(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	out, err := h.run("skill", "install", "--dir", dir, "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "would install") {
		t.Errorf("out = %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "things")); !os.IsNotExist(err) {
		t.Errorf("dry run wrote %s", filepath.Join(dir, "things"))
	}
}

func TestSkillInstallRefusesASymlink(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "things")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.run("skill", "install", "--dir", dir); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("err = %v, want a symlink refusal", err)
	}
}

func TestSkillShowPrintsTheSkill(t *testing.T) {
	h := newHarness(t)
	out, err := h.run("skill", "show")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../../skills/things/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if out != string(want) {
		t.Error("skill show doesn't print skills/things/SKILL.md")
	}
}

// stubClaude puts a claude on PATH that logs its arguments; `claude mcp
// get` succeeds only when registered.
func stubClaude(t *testing.T, h *harness, registered bool) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\necho \"claude $*\" >> '" + h.log + "'\n"
	if !registered {
		script += "if [ \"$1 $2\" = \"mcp get\" ]; then exit 1; fi\n"
	}
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

func TestSetupClaudeInstallsAndRegisters(t *testing.T) {
	h := newHarness(t)
	stubClaude(t, h, false)
	out, err := h.run("setup", "claude")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "skills", "things", "SKILL.md")); err != nil {
		t.Errorf("skill not installed: %v", err)
	}
	if !regexp.MustCompile(`(?m)^claude mcp add --scope user things -- \S+ mcp$`).MatchString(h.calls()) {
		t.Errorf("calls = %q, want claude mcp add", h.calls())
	}
	if !strings.Contains(out, "registered") {
		t.Errorf("out = %q", out)
	}
}

func TestSetupClaudeKeepsAnExistingServer(t *testing.T) {
	h := newHarness(t)
	stubClaude(t, h, true)
	out, err := h.run("setup", "claude")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(h.calls(), "mcp add") {
		t.Errorf("calls = %q, want no mcp add", h.calls())
	}
	if !strings.Contains(out, "already has") {
		t.Errorf("out = %q", out)
	}
}

func TestSetupClaudeDryRunChangesNothing(t *testing.T) {
	h := newHarness(t)
	stubClaude(t, h, false)
	out, err := h.run("setup", "claude", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(h.calls(), "mcp add") {
		t.Errorf("calls = %q, want no mcp add", h.calls())
	}
	if !strings.Contains(out, "would run: claude mcp add --scope user things -- ") {
		t.Errorf("out = %q", out)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "skills", "things")); !os.IsNotExist(err) {
		t.Error("dry run installed the skill")
	}
}

// Every `things …` command line the skill shows is a real command.
func TestSkillNamesOnlyRealCommands(t *testing.T) {
	skill, err := os.ReadFile("../../skills/things/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	root := NewRootCmd("test")
	line := regexp.MustCompile("(?m)(?:^|`)things ((?:[a-z][a-z-]*)(?: [a-z][a-z-]*)?)")
	for _, m := range line.FindAllStringSubmatch(string(skill), -1) {
		c, rest, err := root.Find(strings.Fields(m[1]))
		if err != nil || c == root {
			t.Errorf("SKILL.md shows `things %s`, which isn't a command", m[1])
			continue
		}
		// A second word that isn't a subcommand must be an argument the command takes.
		if len(rest) > 0 && c.HasSubCommands() {
			t.Errorf("SKILL.md shows `things %s`; %q isn't a subcommand of %s", m[1], rest[0], c.CommandPath())
		}
	}
}
