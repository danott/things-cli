---
when: 
deadline: 
tags: 
list: things-cli
heading: Logbook
---

# Let todo complete take the how-it-went note and a completion date

Let `things todo complete` and `todo cancel` take the how-it-went note and a completion date in one step, and give MCP `complete_todo` the same `note` and `completed_at`. Work finished yesterday and ticked off today then lands in yesterday's logbook, with its note.

Priority 10 of 33 · Effort: M

## Why

Notes on how things went live inside the todos, and the goal is to dump the logbook by horizon. Finishing and noting are separate commands today, and a todo ticked off a day late is logged on the wrong day, because the logbook filters on `stopDate` (internal/things/db.go:486-490). Nothing in the CLI or MCP can fix the date afterwards.

## Today

- `todo complete` and `todo cancel` take only `<id>` and set the status through AppleScript (internal/cmd/todo_complete.go:33-61, internal/things/jxa.go:244-255).
- `todo update` has `--append-notes` but no status flag (internal/cmd/todo_update.go:70-85). `UpdateTodoOptions` has no completion date (internal/things/urlscheme.go:145-164).
- MCP `complete_todo` takes only `id` and sends `completed=true` (internal/mcpserver/server.go:542-548). In complete mode the skill calls `append_note`, `remove_tag`, then `complete_todo` (skills/work-things-project/SKILL.md:47-50).
- Both write paths can set the date. `sdef /Applications/Things3.app` lists `completion date` and `cancellation date` as read-write. The URL scheme's `update` takes `completion-date` (ISO8601). The docs say it's ignored if the todo isn't completed or canceled or if the date is in the future, and that `completed` and `completion-date` can't be updated on repeating to-dos.
- Tested on throwaway todos on 2026-11-23:
  - `completion-date` needs a zone: `2026-11-20T09:30:00Z` and `2026-11-17T09:30:00-05:00` applied. `2026-11-18`, `2026-11-15T09:30:00` and a future time were ignored without an error.
  - It applies to completed and canceled todos, and in the same `update` as `completed=true` and `append-notes`.
  - In JXA, setting `completionDate` or `cancellationDate` sticks. One script that sets `notes`, then `status`, then `completionDate` gave the right note, status and `stopDate`.
- Here: 6 open repeating instances; of 184 finished todos, 83 are instances (3 completed, 80 canceled).

## Change

### CLI

```
things todo complete <id> [--note TEXT | --note-file PATH|-] [--completed-at WHEN]
things todo cancel   <id> [--note TEXT | --note-file PATH|-] [--completed-at WHEN]
```

- Stay on AppleScript, as CLAUDE.md and README.md:424 say for complete/cancel: it needs no auth token, and the URL scheme's documented limit on repeating todos doesn't apply (untested; see Still unverified). With either flag, run one JXA script that sets `notes`, then `status`, then `completionDate` (or `cancellationDate`). Encode the id, the note and the date with `json.Marshal`, the date as RFC3339 with its offset (e.g. `new Date("2026-11-22T12:00:00-05:00")`). JavaScript reads a bare `2026-11-22` as UTC midnight, which is the evening before here.
- Note rule, as `append_note` has it (server.go:468-475): blank notes become the text; otherwise old notes, a blank line, the text. Use the helper from “Add things todo note, appending a paragraph as MCP append_note does”: JXA sets `notes` whole, so take its full `notes`, not its `append-notes` value.
- `--completed-at` takes `YYYY-MM-DD`, `YYYY-MM-DDTHH:MM`, RFC3339 or `yesterday`, in local time. A date alone means 12:00 that day, or now if 12:00 today hasn't come yet. Refuse anything later than now. Put the parser in internal/things for “Let todo add and write_todo create todos that are already done” to share.
- On a todo that's already done, `--completed-at` only moves the date. `--dry-run` prints the script.

### MCP

- `complete_todo` gains optional `note` and `completed_at`. Add `CompletionDate` to `UpdateTodoOptions` as `completion-date`, always formatted as RFC3339 with its offset, because Things ignores a date without a zone; send `append-notes`, `completed=true` and `completion-date` in one `update`. Wait until the status, the note's suffix and the day all match. Teach the test fake (server_test.go:33-62) `completion-date`, ignoring one without a zone or in the future, as Things does.
- MCP cancel belongs to “Add single-purpose MCP edits: schedule, move, cancel, change tags”; its tool should take the same parameters.

### Projects

`things project complete` and `project cancel` take the same `--note`, `--note-file` and `--completed-at`, through one JXA script on `project id`. Finished projects' notes are printed by `logbook --md` (logbook_markdown.go, listFinishedProjects in db.go:545).

### Still unverified

Repeating to-dos. None could be made for the test: Things' URL scheme, JSON and AppleScript can't make a to-do repeat, and the GUI couldn't be driven. On a throwaway repeating to-do made in the GUI, check whether the JXA script completes and dates an instance, and whether the URL does. If the URL doesn't, have `complete_todo` say so instead of "Things didn't complete the todo in time".

### Skill

SKILL.md step 5, complete mode: `remove_tag(id, "Working")`, then `complete_todo(id, note)`.

## Coordination

- This item and “Let todo add and write_todo create todos that are already done” both add a completion date. Share one parser and one name: `--completed-at` on the CLI and `completed_at` over MCP, with the same accepted formats and a refusal of future dates. Whichever lands first owns it. This item also covers `project complete/cancel` (see Projects).
- “Redact the auth token in --dry-run and print the exact AppleScript” should land before this item. CLI complete and cancel stay on AppleScript here, and `--dry-run` prints the one JXA script they run. Build that script the way that item builds its exact scripts, so the preview is what runs.
- “Confirm CLI and MCP todo writes in the DB and name what didn't apply” (L) comes after the headline write items: this item, “Let todo add and write_todo create todos that are already done” and “Add things todo note, appending a paragraph as MCP append_note does”. Until it lands, those should wait through the MCP server's existing update and waitFor, which “Confirm CLI and MCP todo writes in the DB and name what didn't apply” then moves into its shared helper, rather than each adding a CLI wait loop of its own.

## Files

- `internal/cmd/todo_complete.go`
- `internal/cmd/project_complete.go`
- `internal/things/jxa.go`
- `internal/things/urlscheme.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `skills/work-things-project/SKILL.md`
- `README.md`
- `CLAUDE.md`

- [ ] `things todo complete <id> --note "Went fine" --completed-at yesterday --dry-run` prints one JXA script that sets notes, status and completion date
- [ ] On a throwaway todo, `things todo show <id> --json` afterwards shows completionDate on yesterday and the note after a blank line
- [ ] `--completed-at` with a future time or an unparseable value exits non-zero and writes nothing; `todo complete <id>` with no flags behaves as before
- [ ] MCP `complete_todo(id, note, completed_at)` sends one `things:///update` with `append-notes`, `completed=true` and `completion-date`, covered by a fake-store test
- [ ] SKILL.md complete mode uses `complete_todo(id, note)`; README todo complete/cancel section, the MCP tool table and the CLAUDE.md example updated
- [ ] `things project complete <id> --note x --completed-at yesterday --dry-run` prints one JXA script on `project id`
- [ ] go test ./... passes
