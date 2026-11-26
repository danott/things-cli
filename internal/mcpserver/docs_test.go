package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danott/things-cli/internal/things"
)

// The README's MCP table, the things skill and the server's
// instructions are what agents read to decide what to call. These tests fail
// when they drift from the tools and frontmatter the server actually has.

// registeredTools maps each tool to its sorted input-schema property names.
func registeredTools(t *testing.T) map[string][]string {
	t.Helper()
	cs := connect(t, newFake())
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string][]string{}
	for _, tool := range res.Tools {
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		args := []string{}
		for name := range schema.Properties {
			args = append(args, name)
		}
		slices.Sort(args)
		tools[tool.Name] = args
	}
	return tools
}

func readRepoFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var backticked = regexp.MustCompile("`([^`]+)`")

// readmeMCPRows returns each tool the README's MCP table documents, with its
// arguments as written (nil when the cell gives no parentheses).
func readmeMCPRows(t *testing.T, readme string) map[string][]string {
	t.Helper()
	start := strings.Index(readme, "\n## MCP server\n")
	if start < 0 {
		t.Fatal("README has no ## MCP server section")
	}
	section := readme[start+1:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	rows := map[string][]string{}
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		first := strings.SplitN(strings.ReplaceAll(line, `\|`, "\x00"), "|", 3)[1]
		for _, m := range backticked.FindAllStringSubmatch(first, -1) {
			cell := strings.ReplaceAll(m[1], "\x00", "|")
			name, rest, hasArgs := strings.Cut(cell, "(")
			var args []string
			if hasArgs {
				args = []string{}
				for _, a := range strings.FieldsFunc(strings.TrimSuffix(rest, ")"), func(r rune) bool { return r == ',' || r == '|' }) {
					if a = strings.TrimSuffix(strings.TrimSpace(a), "?"); a != "" {
						args = append(args, a)
					}
				}
				slices.Sort(args)
			}
			rows[name] = args
		}
	}
	return rows
}

func TestReadmeMCPTableMatchesTools(t *testing.T) {
	tools := registeredTools(t)
	rows := readmeMCPRows(t, readRepoFile(t, "../../README.md"))
	for name, args := range rows {
		want, ok := tools[name]
		if !ok {
			t.Errorf("README MCP table names %q, which the server doesn't register", name)
			continue
		}
		if args != nil && !slices.Equal(args, want) {
			t.Errorf("README gives %s(%s); the server takes (%s)", name, strings.Join(args, ", "), strings.Join(want, ", "))
		}
		if args == nil && len(want) > 0 {
			t.Errorf("README gives %s no arguments; the server takes (%s)", name, strings.Join(want, ", "))
		}
	}
	for name := range tools {
		if _, ok := rows[name]; !ok {
			t.Errorf("tool %q has no row in the README's MCP table", name)
		}
	}
}

var skillTool = regexp.MustCompile("`([a-z]+_[a-z_]+)")

func TestSkillNamesOnlyRegisteredTools(t *testing.T) {
	tools := registeredTools(t)
	args := map[string]bool{}
	for _, a := range tools {
		for _, name := range a {
			args[name] = true
		}
	}
	skill := readRepoFile(t, "../../skills/things/SKILL.md")
	for _, m := range skillTool.FindAllStringSubmatch(skill, -1) {
		if _, ok := tools[m[1]]; !ok && !args[m[1]] {
			t.Errorf("SKILL.md names %q, which is no tool or argument the server registers", m[1])
		}
	}
}

var frontmatterKey = regexp.MustCompile(`(?m)^([a-z-]+):`)

func TestInstructionsShowEveryFrontmatterKey(t *testing.T) {
	now := time.Now()
	doc := things.TodoToMarkdown(&things.Todo{ID: "x", Name: "T", ProjectID: "p", ProjectName: "P", AreaID: "a",
		HeadingName: "H", TagNames: "A", StartBucket: things.StartBucketEvening, ActivationDate: &now,
		CreationDate: &now, ModificationDate: &now, CompletionDate: &now, CancellationDate: &now})
	fm, _, ok := strings.Cut(strings.TrimPrefix(doc, "---\n"), "\n---\n")
	if !ok {
		t.Fatalf("no frontmatter in %q", doc)
	}
	for _, m := range frontmatterKey.FindAllStringSubmatch(fm, -1) {
		if !strings.Contains(instructions, "\n    "+m[1]+":") {
			t.Errorf("TodoToMarkdown writes %q, but the instructions' sample document lacks it", m[1]+":")
		}
	}
}
