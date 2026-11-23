---
when: 
deadline: 
tags: 
list: things-cli
heading: GUI parity
---

# Make Trash match the GUI: projects, no cap, openable items, empty

Make `things trash` list everything the GUI's Trash lists, including trashed projects, with no cap. Let `todo show` and `project show` open trashed items and mark them as trashed, and add `trash --gui` and a guarded `trash --empty`.

Priority 32 of 33 · Effort: M

## Why

The CLI should mirror the Things GUI for agents. Trash is one of the GUI's lists, and the CLI's version leaves out trashed projects, so an agent checking what was deleted gets the wrong answer. The ids it lists can't be opened, `--gui` fails on this one view, and the GUI's Empty Trash has no CLI equivalent. The MCP server stays out of this: it never deletes and doesn't list the Trash.

## Today

- `db.go:282-286` selects `t.type = 0 AND t.trashed = 1 ... LIMIT 50`. Read-only JXA `lists.byName('Trash').toDos.id()` gives 25 ids; `./things trash --json` gives 23. The 2 missing are `type=1, trashed=1` rows (projects), one of them the newest item in the Trash.
- `TestTrashMatchesGUI` (`db_integration_test.go:156`) only checks that the DB ids appear in JXA, so it passes even with the projects missing.
- `./things todo show <id from trash --json>` prints `todo not found` and exits 1: `GetTodo` (`db.go:451`) uses `todosQuery`, which excludes the Trash (`db.go:164-168`).
- `./things project show <trashed project id>` works but prints `status: open` and nothing about the Trash (`GetProject`, `db.go:677-688`).
- `./things trash --gui --dry-run` prints `unknown view: trash (valid: ...)` and exits 1 (`output.go:303-319`). The URL scheme's `show` has no Trash id. `sdef` puts `show` on the `list` class, and JXA gives the Trash's id as `TMTrashListSource`.
- `sdef` has `<command name="empty trash" code="THGSempt">`.

## Change

### List
- In the `trash` case, select `t.type IN (0, 1) AND t.trashed = 1`, keep `ORDER BY t.userModificationDate DESC` (it matches the JXA order) and drop `LIMIT 50`. Set `IsProject` on project rows the way `listFinishedProjects` does (`db.go:575`). Text output marks them, e.g. with a `(project)` suffix. Todos inside a trashed project stay hidden. No heading is trashed in this database, so it's unverified whether the GUI lists trashed headings.
### Open
- Add `Trashed bool` (json `trashed,omitempty`) to `Todo` and `Project`. Add a lookup for one trashed todo by exact id, and have `todo show` fall back to it when `GetTodo` fails. Don't widen `GetTodo`: it matches titles and backs `todo update` and every MCP write (`server.go:358, 502, 552`).
- `TodoToMarkdown` writes `trashed: true` in the frontmatter only when it's set. The parser ignores unknown keys (`markdown.go:164-221`). `project show` reads `trashed` and shows it the same way.
### GUI
- `trash --gui` runs this AppleScript instead of the URL scheme, and `--dry-run` prints it:
```applescript
tell application "Things3"
  activate
  show list id "TMTrashListSource"
end tell
```
### Empty
- `things trash --empty` counts what the Trash lists and asks `Permanently delete N items from the Trash? [y/N]`. `--yes` skips the question. Without it, the command refuses when stdin isn't a terminal. It runs `tell application "Things3" to empty trash`. `--dry-run` prints the count and the script. Never add it to MCP.

## Coordination

- This item's guarded `trash --empty` and “Make tag delete and area delete show what they'd remove, and need --yes” should share one `--yes` convention and one way of reporting counts.

## Files

- `internal/things/db.go`
- `internal/things/types.go`
- `internal/things/markdown.go`
- `internal/things/jxa.go`
- `internal/cmd/view.go`
- `internal/cmd/todo_show.go`
- `internal/cmd/project_show.go`
- `internal/output/output.go`
- `internal/things/db_integration_test.go`
- `README.md`

- [ ] `things trash --json` returns the same ids as JXA `lists.byName('Trash').toDos.id()` (25 today), with projects marked `"isProject": true` and todos inside a trashed project left out
- [ ] `TestTrashMatchesGUI` checks that the DB and JXA Trash ids are equal, not just that one contains the other
- [ ] `things todo show <trashed id> --md` and `--json` show the todo with `trashed: true`, while title lookups, `todo update` and the MCP tools still find only live todos
- [ ] `things project show <trashed project id>` shows `trashed: true`
- [ ] `things trash --gui --dry-run` prints the AppleScript and exits 0
- [ ] `things trash --empty --dry-run` prints the count and script and deletes nothing, and `things trash --empty < /dev/null` without `--yes` refuses
- [ ] README updated
- [ ] go test ./... passes
