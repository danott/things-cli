---
when: 
deadline: 
tags: 
list: things-cli
heading: Logbook
---

# Add things todo note, appending a paragraph as MCP append_note does

Add `things todo note <id|title> <text|->`, which appends a paragraph to a todo's notes the way MCP append_note does, and give `--append-notes` the same blank-line rule. Notes added from the shell then read as their own paragraph in `logbook --md`.

Priority 9 of 33 · Effort: S

## Why

How-it-went notes live inside the todos and get reviewed with `things logbook`. An agent or script using the CLI instead of MCP has only `todo update --append-notes`. It takes an id only and can't read stdin, and the new note joins the last paragraph. One rule for appending, shared by the CLI and the MCP server, keeps those notes readable. “Let todo complete take the how-it-went note and a completion date” can reuse the same helper.

## Today

- `todo update --append-notes` and `project update --append-notes` copy the flag straight into the URL (internal/cmd/todo_update.go:72, internal/things/urlscheme.go:127; internal/cmd/project_update.go:39, urlscheme.go:174):

```
$ ./things todo update ABC --auth-token DUMMY --append-notes "How it went: fine" --dry-run
things:///update?append-notes=How%20it%20went%3A%20fine&auth-token=DUMMY&id=ABC
```

- MCP append_note adds `"\n"` when the notes aren't blank, because "Things puts a line break before appended notes" (internal/mcpserver/server.go:463-477; the test fake does the same at server_test.go:50-53). Tested on throwaway todos on 2026-11-23: Things joins `append-notes`, in `things:///update` and in `things:///json`, with a single line break, so that extra `"\n"` is what makes the blank line. In the real database, all 20 todos with a `Claude:` hand-back paragraph have a blank line before it.
- So a note appended from the CLI starts on the next line with no blank line before it. `logbook --md` indents the notes as one block (internal/output/logbook_markdown.go:111-115, 166-177), so Markdown renders the old last line and the new note as one paragraph.
- There is no `todo note`. Only `things json` reads stdin (internal/cmd/json.go:44-53).

## Change

### Shared rule
Add one helper in internal/things, e.g. `AppendedNotes(existing, text string) (notes, appendValue string)`. It trims `text`. With blank `existing`, both values are `text`. Otherwise `notes` is `existing + "\n\n" + text` and `appendValue` is `"\n" + text`, because Things adds the other line break itself. MCP `appendNote` (server.go:468-474) sends `appendValue`; a JXA write that sets `notes` whole uses `notes`.

### New command
Add `things todo note <id|title> <text|->` in internal/cmd/todo_note.go and register it in internal/cmd/todo.go:
- `-` reads the text from stdin. Don't read stdin implicitly, because an agent's shell can leave it open. Empty text is an error, as in MCP.
- Find the todo with `db.GetTodo`, which takes a title or id and includes completed and canceled todos (internal/things/db.go:168, 451). Build `things.UpdateTodo(todo.ID, token, UpdateTodoOptions{AppendNotes: appendValue})`. With `--dry-run`, print the URL; otherwise open it.
- Leave duplicate titles to “Resolve titles and ids one way in every command; refuse ambiguity”, and waiting for the write to “Confirm CLI and MCP todo writes in the DB and name what didn't apply”.

```bash
things todo note <id> "How it went: shipped, import was slow"
git log -1 --format=%B | things todo note <id> -
```

### Same rule for --append-notes
`todo update --append-notes` and `project update --append-notes` read the current notes (`GetTodo`, `GetProject`) and pass the text through the helper.

### Verified
`things:///update` with `append-notes` works on completed and canceled todos (tested on throwaways on 2026-11-23). The todo keeps its status and its completion date, so `todo note` needs no special case for logbook items.

## Coordination

- “Confirm CLI and MCP todo writes in the DB and name what didn't apply” (L) comes after the headline write items: “Let todo complete take the how-it-went note and a completion date”, “Let todo add and write_todo create todos that are already done” and this item. Until it lands, those should wait through the MCP server's existing update and waitFor, which “Confirm CLI and MCP todo writes in the DB and name what didn't apply” then moves into its shared helper, rather than each adding a CLI wait loop of its own.

## Files

- `internal/things/notes.go`
- `internal/things/notes_test.go`
- `internal/cmd/todo_note.go`
- `internal/cmd/todo.go`
- `internal/cmd/todo_update.go`
- `internal/cmd/project_update.go`
- `internal/mcpserver/server.go`
- `README.md`
- `CLAUDE.md`

- [ ] `things todo note <id> x --dry-run` prints an update URL with `append-notes=x` for a todo with no notes and `append-notes=%0Ax` for one with notes
- [ ] `echo x | things todo note <title> - --dry-run` reads the text from stdin; empty text is an error
- [ ] `todo update --append-notes` and `project update --append-notes` with --dry-run show the leading `%0A` when notes exist
- [ ] MCP append_note uses the shared helper and TestAppendNoteAddsABlankLine still passes
- [ ] Helper unit tests cover blank notes, existing notes and text trimming
- [ ] README and CLAUDE.md updated
- [ ] go test ./... passes
