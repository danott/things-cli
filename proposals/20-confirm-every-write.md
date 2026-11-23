---
when: 
deadline: 
tags: 
list: things-cli
heading: Agents & MCP
---

# Confirm CLI and MCP todo writes in the DB and name what didn't apply

Move the MCP server's wait-for-Things check into one shared helper that checks every field a write sends, and use it for CLI todo writes too. Agents get the new id and the todo as Things has it, or an error naming what didn't apply.

Priority 20 of 33 · Effort: L

## Why

- `things todo add` prints nothing, so an agent has to search by title for what it just made.
- CLI URL-scheme writes exit 0 whether or not Things applied them. A wrong tag, list or id goes unnoticed.
- MCP says "Every write waits until Things has applied it" (server.go:80) but checks only some fields, so it can report a move that never happened and time out on a write that did apply.

## Today

### CLI
- todo add, update, duplicate and incomplete end in `return b.Open()` (todo_add.go:53, todo_update.go:64, todo_duplicate.go:32, todo_complete.go:26); `OpenURL` runs `open -g` (urlscheme.go:71). No output, exit 0.
- complete and cancel use AppleScript (todo_complete.go:43, :58): an unknown id errors, success prints nothing.
- `things json` exits 0 even when Things rejects the payload. Tested on 2026-11-23: one `completion-date` without a zone made Things drop the whole payload, every create and update in it, with no error from `open` or the CLI.

### MCP (scratch tests on the repo's fake store)
- `matches` checks title, notes, status, tags and checklist only (server.go:395-415). A write_todo whose when, deadline and list were dropped returned success with the old `when:`.
- It compares against `strings.TrimSpace(title)` (server.go:396) but sends the title untrimmed. An unedited write_todo of "A " timed out. 3 todos in the real database have padded titles.
- Tags must match exactly (server.go:402-405). With one unknown tag the notes applied, yet it answered "Things didn't apply the change in time".
- Create takes the newest same-title todo since now minus 2s (server.go:427). A dropped second same-title create returned the first todo.
- append_note counts `HasSuffix(notes, text)` as done before writing (server.go:476, :556). Appending "fail" to "Tests still fail" opened nothing.
- Things' URL docs: unknown tags aren't applied, a missing heading is ignored.

## Change

### Shared helper
Add `internal/things/apply.go`, an `Applier{Store, Open, Timeout, Interval}`:
- Create: note the ids of todos with that title (new `TodosTitled`), open, poll for a new id.
- Update: `GetTodo` first and send its uuid. Poll until every field the write carries matches: title and checklist names trimmed both sides, notes, status, completion date (its local day), tags as a set, when (date; evening also `StartBucket`; anytime and someday need `t.start`, which `todosSelect` doesn't read yet), deadline, list/list-id, heading/heading-id. Flags map the same way (`--append-notes`: notes end with it; `--add-tags`: tags include them).
- Before writing, fail on tags not in `ListTags` and lists not among projects and areas, naming the ones that exist.
- On timeout, name each unmet field: `Things didn't apply: when (asked 2026-12-01, has 2026-11-22)`. If only the heading is unmet, answer with the todo and a note.

### MCP
All five write tools use the Applier. append_note is done when notes equal the text or end with "\n" plus it.

### CLI
todo add, update (flags and `--edit`), duplicate, complete, cancel and incomplete wait 5s and print `<id>  <title>`, or the todo with `--json`/`--md`. Not seen in time: exit 1 naming what's missing; for add and duplicate, say to check before retrying. `--no-wait` keeps today's behaviour; `--dry-run` never waits. If the database can't be opened, fail before writing and suggest `--no-wait`. Duplicate finds the copy as a new id with the copy's title. If Things isn't running, `open -g` launches it. Start the wait once Things answers, or allow a longer first wait, so a create isn't reported as failed and then retried into a duplicate. project add/update are out of scope. So is waiting in `things json`, which can't know what a payload should change. Its `--help` should say that exit 0 only means the URL was opened, and that one `completion-date` without a zone makes Things drop the whole payload.

## Coordination

- This item (L) comes after the headline write items: “Let todo complete take the how-it-went note and a completion date”, “Let todo add and write_todo create todos that are already done” and “Add things todo note, appending a paragraph as MCP append_note does”. Until it lands, those should wait through the MCP server's existing update and waitFor, which this item then moves into its shared helper, rather than each adding a CLI wait loop of its own.

## Files

- `internal/things/apply.go`
- `internal/things/apply_test.go`
- `internal/things/db.go`
- `internal/things/types.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `internal/cmd/todo_add.go`
- `internal/cmd/todo_update.go`
- `internal/cmd/todo_duplicate.go`
- `internal/cmd/todo_complete.go`
- `README.md`
- `CLAUDE.md`

- [ ] A fake-store test where Things drops a when, deadline or list change makes write_todo return an error naming those fields
- [ ] An unedited write_todo of a todo titled "A " (trailing space) succeeds
- [ ] write_todo or todo add with an unknown tag or list fails before any URL is opened and names the existing ones
- [ ] A dropped second create with the same title is an error, not the earlier todo
- [ ] append_note of "fail" to notes "Tests still fail" opens an update
- [ ] `things todo add "X"` prints the new id and title, `--json` prints the todo, `--no-wait` prints nothing
- [ ] README, CLAUDE.md and the MCP instructions describe the wait, --no-wait and the fail-fast checks
- [ ] go test ./... passes
