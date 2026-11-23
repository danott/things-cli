---
when: 
deadline: 
tags: 
list: things-cli
heading: Correctness
---

# Make the Markdown round-trip lossless for checklists and notes

Writing back an unedited todo document through `todo update --edit`, the TUI or MCP write_todo can change the todo: canceled checklist items reopen and task-list lines in the notes move into the checklist. Make an unedited write-back keep every checklist item's state and the notes as they are (“Make document write-back send only what changed, including clears” then stops re-sending them), and reject unknown statuses.

Priority 16 of 33 · Effort: M

## Why

get_todo, edit, write_todo is how an agent changes a todo, and how-it-went notes live inside tasks. A write-back that reopens checklist items or pulls a task list out of the notes loses that record silently. A diff-based write-back (“Make document write-back send only what changed, including clears”) also needs a lossless parse to tell a real edit from a rendering loss.

## Today

- Canceled checklist items render as `- [ ]` (internal/things/markdown.go:46-51). ParsedChecklistItem has only `Completed` (:12-15), so BuildTodoUpdateJSON never sends `canceled` (:261-264, :321-326). The logbook exporter already writes `- [-]` (internal/output/logbook_markdown.go:119-125). One completed todo in this database has 10 canceled items of 14; `todo show <id> --md` prints all 10 as `- [ ]`.
- parseBody (markdown.go:343-364) takes every `- [ ] `/`- [x] ` line anywhere in the body as a checklist item. In a scratch test, notes `How it went:\n- [x] did it\n- [ ] follow up` with no checklist came back as notes `How it went:` plus two checklist items. No todo has such notes yet; append_note can add them.
- `- [X]` and `- [-]` lines stay in the notes.
- SplitFrontmatter needs `---\n` (:153). A CRLF document parsed to title `"Title\r"` with the frontmatter in the notes. Only write_todo normalizes (internal/mcpserver/server.go:339).
- An empty title renders as `# `, and `title == ""` (:347) lets a later `# Section` line in the notes become the title.
- `strings.TrimSpace` on the notes (:362) drops the first line's indentation.
- Any status but exactly `completed`/`canceled` means open (:196-206): `done`, `Completed`, `cancelled` and blank all reopen.
- `matches` treats items as completed or not (server.go:410); the test fake ignores `canceled` (server_test.go:63-99).

## Change

### Checklist states
- Replace `Completed bool` in ParsedChecklistItem with `Status Status`. TodoToMarkdown writes `- [-] ` for canceled items. parseBody reads `- [ ] `, `- [x] `, `- [X] `, `- [-] `. BuildTodoUpdateJSON sends `"canceled": true`, which the Things JSON docs say takes priority over `completed`. Tested on 2026-11-23: a JSON create or update with `"canceled": true` on a checklist item leaves it canceled.
- `matches` compares item status three ways; the fake applies `canceled`.
- Drop the stale comment at markdown.go:41-43.

### Task lists in notes
Escape instead of guessing. TodoToMarkdown adds a `\` to any notes line matching `^\\*- \[[ xX-]\] `. parseBody strips one `\` from lines matching `^\\+- \[[ xX-]\] ` and keeps them in the notes. Unescaped checklist lines stay checklist items, as documented.

### Parsing
- Normalize `\r\n` at the top of SplitFrontmatter, which every parser goes through; drop server.go:339.
- Take the first `# ` line as the title with a found flag, even when empty.
- Trim only leading and trailing blank lines from the notes.
- Trim and lower-case `status:`: `open`, `completed`, `canceled` or `cancelled`. Blank leaves it alone. Anything else is an error, `status "done" must be open, completed or canceled`, returned from ParseTodoMarkdownForUpdate.

### Docs
Show `- [-]` and the `\- [` escape in the MCP instructions (server.go:54-79) and README "Editor format" (README.md:162-182).

## Coordination

- “Make todo show --md the same round-trip document get_todo returns”, this item, “Make document write-back send only what changed, including clears”, “Show This Evening, Someday, reminders and repeats as Things does” and “Add --file and stdin Markdown input to todo add and todo update” all edit markdown.go's parser and OmitUnchangedTodoFields, so do them in that order. They also need one meaning for a blank `when:`. The MCP instructions say "blank: no start date" (server.go:61), “Make document write-back send only what changed, including clears” makes a blank clear the date, and “Show This Evening, Someday, reminders and repeats as Things does” prints anytime and someday explicitly. Settle it once, in “Show This Evening, Someday, reminders and repeats as Things does”'s vocabulary table.

## Files

- `internal/things/markdown.go`
- `internal/things/markdown_test.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `README.md`

- [ ] A write_todo that edits a todo with canceled checklist items sends `"canceled":true` for each, and they stay canceled (test with the fake)
- [ ] A todo with no checklist whose notes end in `- [x]`/`- [ ]` lines round-trips with its notes unchanged and no checklist items
- [ ] `- [X]` parses as completed and `- [-]` as canceled
- [ ] A CRLF document parses the same as its LF version, with the normalization in writeTodo removed
- [ ] An empty-titled todo with a `# ` line in its notes, and notes starting with indentation, both round-trip unchanged
- [ ] `status: done` fails in `todo update --edit` and write_todo with an error naming open, completed and canceled; `status: Cancelled` cancels
- [ ] README editor format and the MCP instructions show `- [-]` and the `\- [` escape
- [ ] go test ./... passes
