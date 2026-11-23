---
when: 
deadline: 
tags: 
list: things-cli
heading: GUI parity
---

# Create projects with headings from Markdown, and reopen or copy them

Let `things project add --file` and a new MCP `create_project` build a project with headings and todos from one Markdown document, add MCP `get_project`, and add `project incomplete` and `project duplicate`. An agent can then file a queue of work into a new, sectioned project, as the GUI does.

Priority 29 of 33 · Effort: L · Depends on: “Make project show and a new area show mirror the GUI pages”

## Why

A project page in the GUI is notes, headings and todos. An agent that plans work, like this audit, needs to create that page in one step. Today headings take hand-written JSON, and the MCP server can't create a project at all: the work-things-project skill can work a queue, but no agent can file one. Things only makes headings when a project is created, so the create step is where this has to happen. Reopen and duplicate are GUI verbs that `todo` already has.

## Today

- `project add` takes `--todos`, a flat list of titles (internal/cmd/project_add.go:27-34, internal/things/urlscheme.go:201-225).
- Headings need raw JSON through `things json` (README.md:316-335).
- `ProjectToMarkdown` (internal/things/markdown.go:58-79) has no parser.
- MCP's only project tool is `list_projects` (internal/mcpserver/server.go:109-157). `write_todo` with an unknown `list:` lands in the Inbox (server.go:452-453).
- `things project --help` has no `incomplete` or `duplicate`, which `todo` has (todo_complete.go:10-31, todo_duplicate.go:10-46). `UpdateProjectOptions.Status` has no flag (urlscheme.go:197).
- The URL scheme docs make JSON project `items` (to-dos, headings) create-only and give update-project `duplicate` and `completed=false`. `sdef` has no heading class.

## Change

### Project document

Parse the document `project show --md` prints once “Make project show and a new area show mirror the GUI pages” lands (indented here):

```markdown
  ---
  area: Work
  ---

  # Q2 Planning

  Project notes.

  ## Research

  - [ ] Market analysis
    Notes for this todo.
  - [x] Competitor review
```

- Frontmatter: `when`, `deadline`, `tags`, `area`, `area-id`.
- The first `# ` line is the title; lines before the first heading or todo are notes.
- `## ` (or `### `, as `todo list --md` prints) starts a heading.
- `- [ ]` is a todo under the latest heading, `- [x]` a completed one; indented lines below are its notes.

Add `ParseProjectMarkdown` and `BuildProjectCreateJSON` to internal/things/markdown.go, emitting `[{"type":"project","attributes":{...,"items":[...]}}]` for things:///json. A create needs no auth token. `- [x]` todos are sent with `completed: true` and no date, so Things logs them at the time of the write. Tested on 2026-11-23: a project create's items also take a zoned `completion-date`, so a later change could date them.

### CLI

- `things project add --file plan.md` (`--file -` reads stdin; reuse “Add --file and stdin Markdown input to todo add and todo update”'s reader if it has landed).
- `things project incomplete <id>`: update-project `completed=false`.
- `things project duplicate <id>` with `--title`, `--when`, `--deadline`, `--tags`, `--area`: update-project `duplicate=true`. On a throwaway project on 2026-11-23, the copy kept its headings, its open and completed todos (with their completion dates) and their checklist items. Say so in `--help`.
- `project add --help` and the README say headings can only be made with a new project; use `todo add --heading` for an existing one.

### MCP

- `get_project(id or title)`: the project document. Read-only.
- `create_project(markdown)`: opens the JSON URL, waits with a new `NewestProjectTitled(title, since)` (like `NewestTodoTitled`, db.go:775), and answers with the `get_project` document. If `area:` names no area, say so as `write_todo` does. It only adds.
- Describe the project document in the server instructions (server.go:54-81) and teach the test fake to apply project JSON.

Out of scope: `project update --edit` (after “Make document write-back send only what changed, including clears”) and `--completed-at`.

## Coordination

- “Make project show and a new area show mirror the GUI pages” and this item both add a read-only MCP get_project. Keep it in “Make project show and a new area show mirror the GUI pages”, since this item already depends on it, and take it out of this item.

## Files

- `internal/things/markdown.go`
- `internal/things/markdown_test.go`
- `internal/things/urlscheme.go`
- `internal/things/db.go`
- `internal/cmd/project.go`
- `internal/cmd/project_add.go`
- `internal/cmd/project_complete.go`
- `internal/cmd/project_duplicate.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `README.md`
- `CLAUDE.md`

- [ ] `things project add --file plan.md --dry-run` prints one things:///json URL whose project items hold the headings and todos in document order
- [ ] A unit test in markdown_test.go parses a project document with notes, two headings, open and completed todos and todo notes into the expected JSON
- [ ] MCP `create_project` creates a project with headings and answers with its `get_project` document; server_test.go covers it with the fake
- [ ] `things project incomplete <id> --dry-run` prints update-project with completed=false, and `things project duplicate <id> --dry-run` prints duplicate=true
- [ ] `project add --help` and the README say headings can only be created with a new project
- [ ] README, CLAUDE.md and the MCP server instructions updated
- [ ] go test ./... passes
