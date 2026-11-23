---
when: 
deadline: 
tags: 
list: things-cli
heading: Agents & MCP
---

# Add --file and stdin Markdown input to todo add and todo update

Let `things todo add` and `things todo update` read the todo document from a file or stdin, through one write path shared with `--edit` and MCP `write_todo`. Scripts and agents get write_todo from the shell without faking an editor.

Priority 18 of 33 · Effort: M · Depends on: “Make todo show --md the same round-trip document get_todo returns”

## Why

The CLI is meant for agents. MCP `write_todo` takes a whole Markdown todo; the CLI takes one only through an interactive editor. The one workaround, `VISUAL=tee things todo add --edit < t.md`, is undocumented and echoes the document.

The three copies of the document write path have drifted: the CLI's lacks MCP's title check and CRLF handling, and sends a title as the id. CLAUDE.md has agents hand-write checklist JSON that this path builds from `- [x]` lines.

## Today

- `todo_add.go:21-43`, `todo_update.go:28-57`: a document comes only from `openInEditor`. Field flags given with `--edit` are dropped:
```
$ printf -- '---\nlist: X\n---\n\n# T\n' | VISUAL=tee things todo add --edit --tags Bar --dry-run | tail -1
things:///add?list=X&title=T
```
- `todo update "<title>" --edit` finds the todo by title (`db.go:451`) but builds the JSON with `args[0]` (`todo_update.go:47`); a `--dry-run` on a real todo sent the title as the id.
- `ParseTodoMarkdown` ignores `id:` (`markdown.go:164-187`), so a get_todo document fed to `add` makes a duplicate.
- MCP turns CRLF into LF (`server.go:339`); the CLI doesn't, so a CRLF file's frontmatter becomes notes. So does an empty `---`/`---` block (`markdown.go:152-162`).
- `editor.go:35` and `interactive.go:566` run `$EDITOR` as one program name:
```
$ EDITOR="true --wait" things todo add x --edit --dry-run
editor: exec: "true --wait": executable file not found in $PATH
```
- Parse/omit/build is copied in `todo_update.go:41-56`, `interactive.go:728-750`, `server.go:357-374`.

## Change

### One document path (internal/things/markdown.go)
- `AddFromMarkdown(src)`: CRLF to LF, parse, require a title.
- `UpdateFromMarkdown(current *Todo, src)`: the same, then `OmitUnchangedTodoFields` and `BuildTodoUpdateJSON(current.ID, ...)`. Also return the parsed title, options and checklist for `matches` (`server.go:395`).
- Use both for `--edit` and `--file`, in `mcpserver.createTodo`/`updateTodo`, and in `applyEdit` if the TUI remains.
- Let `SplitFrontmatter` accept an empty block.

### Flags
- `things todo add --file PATH|-`: one document per call, no title argument. A document with `id:` is refused with a pointer to `todo update`.
- `things todo update [<title_or_id>] --file PATH|-`. The id comes from the argument, else the document's `id:`; both given and different is an error.
- `--file` and `--edit` exclude each other and every field flag. Mark each pair: one `MarkFlagsMutuallyExclusive` call with all names would also make `--notes` and `--when` exclusive. `--dry-run`, `--reveal`, `--auth-token` still apply.
- Output stays as today (see “Confirm CLI and MCP todo writes in the DB and name what didn't apply”). `status:` and `- [x]` on add are out of scope (“Let todo add and write_todo create todos that are already done”, “Make the Markdown round-trip lossless for checklists and notes”).

### Editor
Run it as git does, `exec.Command("sh", "-c", ed+" \"$@\"", ed, path)`, behind one `editor.Cmd(path)` for `Open` and the TUI. Add `editor_test.go` with a script editor that takes `--wait`.

### Docs
README: `--file` under "Editor format". CLAUDE.md "Completing checklist items": `things todo show <id> --md > t.md`, edit `- [x]` lines, `things todo update <id> --file t.md`. That needs “Make todo show --md the same round-trip document get_todo returns”: `show --md` appends checklist ids (`output.go:157`) and writes `project:` not `list:`, so writing it back would rename every item.

## Coordination

- “Make todo show --md the same round-trip document get_todo returns”, “Make the Markdown round-trip lossless for checklists and notes”, “Make document write-back send only what changed, including clears”, “Show This Evening, Someday, reminders and repeats as Things does” and this item all edit markdown.go's parser and OmitUnchangedTodoFields, so do them in that order. They also need one meaning for a blank `when:`. The MCP instructions say "blank: no start date" (server.go:61), “Make document write-back send only what changed, including clears” makes a blank clear the date, and “Show This Evening, Someday, reminders and repeats as Things does” prints anytime and someday explicitly. Settle it once, in “Show This Evening, Someday, reminders and repeats as Things does”'s vocabulary table.

## Files

- `internal/things/markdown.go`
- `internal/things/markdown_test.go`
- `internal/cmd/todo_add.go`
- `internal/cmd/todo_update.go`
- `internal/mcpserver/server.go`
- `internal/editor/editor.go`
- `internal/editor/editor_test.go`
- `internal/interactive/interactive.go`
- `README.md`
- `CLAUDE.md`

- [ ] `things todo add --file t.md --dry-run` and `things todo add --file - --dry-run < t.md` print the same add URL that `--edit` gives for that document
- [ ] `things todo add --file` with a document carrying `id:` exits non-zero and names `todo update`
- [ ] `things todo update "<title>" --file t.md --dry-run` (and `--edit`) sends the todo's uuid as the JSON id, not the title
- [ ] `things todo update --file t.md` takes the id from the frontmatter, and a different id argument is an error
- [ ] `things todo add --file t.md --tags X` fails with a flag-conflict error instead of dropping --tags
- [ ] An editor set as `"<cmd> --wait"` works, covered by internal/editor/editor_test.go; CRLF and empty-frontmatter documents parse like LF ones in markdown_test.go
- [ ] README and CLAUDE.md updated
- [ ] go test ./... passes
