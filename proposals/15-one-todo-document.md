---
when: 
deadline: 
tags: 
list: things-cli
heading: Correctness
---

# Make todo show --md the same round-trip document get_todo returns

`todo show --md` prints a different todo document from the one get_todo returns and write_todo reads, though the docs say they are the same. Print one document everywhere, with the extra read-only fields after the editable ones, so anything an agent reads can be written back.

Priority 15 of 33 · Effort: S

## Why

Agents read a todo with the CLI or MCP, edit it, and write it back. README.md:382 tells them `todo show --md` is get_todo's format. It isn't. If you pass that output to write_todo, every checklist item gets renamed to `Title (<id>)`. A single document also keeps the promise of 657e9e0: `--md` carries what `--json` does, without a second dialect to keep in step.

## Today

- Plain `todo show` prints `things.TodoToMarkdown` (internal/output/output.go:98-100). `--md` prints a second dialect, `PrintTodoMarkdown` (output.go:102-163, called at internal/cmd/todo_show.go:73). get_todo uses TodoToMarkdown (internal/mcpserver/server.go:324-325).
- On a real todo in a project, plain frontmatter keys are `id status when deadline tags list heading`. With `--md` they are `id status project project-id tags created modified`. `--md` prints checklist lines as `- [ ] Title (<checklist-id>)` (output.go:157).
- README.md:382, internal/cmd/mcp.go:13-15 and internal/mcpserver/server.go:1-4 all say the formats are the same.
- I parsed `--md` output with ParseTodoMarkdownForUpdate in a scratch `go test -overlay`. The checklist titles came back as `Pack (c1)` and went into the payload that way. Placement was kept: list and heading are blank, so nothing was sent for them.
- The MCP instructions (server.go:54-81) show no `heading:` line, though TodoToMarkdown prints one (internal/things/markdown.go:30).
- 657e9e0 kept TodoToMarkdown narrow because "the TUI and `todo update` rely on its narrow, stable shape". The update parser's switch skips keys it doesn't know (markdown.go:189-223), so read-only lines change nothing on write.
- `list-id` and `heading-id` are different: the parser reads them (markdown.go:215-222), and an id wins over a name (markdown.go:115). In the scratch test, a document with an edited `heading:` and the todo's own `heading-id` sent no move.

## Change

1. In `TodoToMarkdown` (markdown.go:18-56), keep the editable block as it is: id, status, when, deadline, tags, list, heading, always printed. After it, print these read-only lines only when they have a value: `project-id`, `area-id`, `start-bucket` (as output.go:127-131 prints it now), and `created`, `modified`, `completed`, `canceled` in RFC 3339. Never print `list-id` or `heading-id`.
2. In `todo_show.go`, make both plain and `--md` output print `TodoToMarkdown`. Delete `PrintTodoMarkdown`. Checklist ids stay in `--json`.
3. Update the MCP instructions block. Add `heading: <heading within that project>` after `list:`. Add a sentence saying the lines after heading are for reading and are ignored on write, and that `list-id`/`heading-id` may replace the names.
4. Docs: README.md:382 becomes "as `todo show` prints it". Fix the Long text in mcp.go and the package doc in server.go to match.
5. Tests. Add a mcpserver test that renders a fully populated todo and fails if any frontmatter key it prints is missing from `instructions`. Add a round-trip test in markdown_test.go next to line 97: the same todo, with checklist ids and every date set, goes through ParseTodoMarkdownForUpdate, OmitUnchangedTodoFields and BuildTodoUpdateJSON. The payload must have no when, list or heading keys, and checklist titles must equal the item names.

The TUI detail view and `todo update --edit` share this function. They pick up the read-only lines, which the parser ignores.

Out of scope, left to other to-dos: `project show` (“Make project show and a new area show mirror the GUI pages”), what a blank field means on write (“Make document write-back send only what changed, including clears”), checklist and notes edge cases (“Make the Markdown round-trip lossless for checklists and notes”), and how `when` shows This Evening or Someday (“Show This Evening, Someday, reminders and repeats as Things does”).

## Coordination

- This item, “Make the Markdown round-trip lossless for checklists and notes”, “Make document write-back send only what changed, including clears”, “Show This Evening, Someday, reminders and repeats as Things does” and “Add --file and stdin Markdown input to todo add and todo update” all edit markdown.go's parser and OmitUnchangedTodoFields, so do them in that order. They also need one meaning for a blank `when:`. The MCP instructions say "blank: no start date" (server.go:61), “Make document write-back send only what changed, including clears” makes a blank clear the date, and “Show This Evening, Someday, reminders and repeats as Things does” prints anytime and someday explicitly. Settle it once, in “Show This Evening, Someday, reminders and repeats as Things does”'s vocabulary table.

## Files

- `internal/things/markdown.go`
- `internal/things/markdown_test.go`
- `internal/output/output.go`
- `internal/cmd/todo_show.go`
- `internal/cmd/mcp.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `README.md`

- [ ] `things todo show <id>` and `things todo show <id> --md` print identical output, the same text get_todo returns
- [ ] Neither prints checklist ids; `things todo show <id> --json` still includes them
- [ ] The document prints created and modified (plus project-id, area-id, start-bucket, completed, canceled when set) after heading:, and never prints list-id or heading-id
- [ ] A round-trip test shows an unedited document sends no when/list/heading and keeps checklist titles unchanged
- [ ] A mcpserver test fails if TodoToMarkdown prints a key the instructions don't mention, and the instructions show heading:
- [ ] PrintTodoMarkdown is deleted; README.md, `things mcp --help` and the mcpserver package doc describe one document
- [ ] go test ./... passes
