---
when: 
deadline: 
tags: 
list: things-cli
heading: GUI parity
---

# Date repeating todos and add Tomorrow, Deadlines and Repeating views

Give repeating templates their next date instead of Things' 4001-01-01 deadline placeholder, group Upcoming by day, and add the GUI's Tomorrow, Deadlines and Repeating lists, so agents see when recurring work lands and what is due.

Priority 30 of 33 · Effort: L

## Why

- 20 of Upcoming's 32 rows have no date, so an agent can't tell when they land, while the GUI shows each one on its day.
- 4001-01-01 stands for "deadline on each repeat date". Printing it misleads. The URL scheme docs say when and deadline "cannot be updated on repeating to-dos", so a write_todo round-trip that sends it back would likely fail (unverified).
- Tomorrow, Deadlines and Repeating are GUI lists and URL scheme `show` ids. The CLI has none of them.
- Cultured Code's Today article says a todo shows in Today when its start date, deadline or repeat matches today. The query checks only the start date.

## Today

- `db.go:144-159`: todosSelect reads no `rt1_*` or `t2_deadlineOffset` column. Upcoming (`db.go:259-270`) returns the same 32 ids, in the same order, as JXA Upcoming.
- `./things upcoming --json`: 20 rows (all templates) have no activationDate, and 4 have dueDate 4001-01-01. JXA has the same gaps, so the dates have to come from SQL. 15 templates have `rt1_nextInstanceStartDate`. The other 5 repeat after completion, already have an open instance, and sort last.
- `./things todo show <template>` prints `when: ` and `deadline: 4001-01-01` (`markdown.go:18-31`, and get_todo too). `OmitUnchangedTodoFields` (`markdown.go:105`) drops only an unchanged when.
- `./things upcoming` prints 32 titles with no day breaks (`output.go:14-90`).
- The `views` lists (`cmd/view.go:15`, `mcpserver/server.go:245`) don't include tomorrow, deadlines or repeating. `ViewNameToShowID` (`output.go:304`) already maps tomorrow and deadlines.
- The unused `tomorrow` case (`db.go:287-290`) gets 4 rows. JXA Tomorrow has 10: those 4 plus 6 templates whose next date is tomorrow. `db_integration_test.go:232` says JXA has no Tomorrow list, but it does.
- Today (`db.go:250-252`) checks only `startDate`, and nothing reads `deadlineSuppressionDate`. Tested on throwaway todos on 2026-11-23: Inbox todos with a deadline of today or yesterday and no start date appeared in JXA's Today list at once. Anytime and Someday todos with today's deadline didn't, at least in the seconds after they were made. `things today` showed none of them.

## Change

### 1. Template dates
- Select `rt1_recurrenceRule IS NOT NULL`, `rt1_repeatingTemplate`, `rt1_nextInstanceStartDate` and `t2_deadlineOffset`. Add `Repeating` (true on templates) and `RepeatingTemplateID` (set on instances) to Todo.
- Set a template's ActivationDate to its next instance date. Never decode a template's deadline. Expose `deadlineOffsetDays` instead (units unverified; all 4 rows here are 0). Put this in a pure helper and unit-test it.
- For a template, `OmitUnchangedTodoFields` drops an unchanged when and deadline. `todo update` and write_todo refuse a changed one.

### 2. Upcoming by day
- Keep the current order. In text and `--md`, put `Tomorrow` first, then the next six days by weekday and date, then months and years (unverified; follow the GUI). Templates with no date go last. JSON only gains the new fields.

### 3. New views
- `things tomorrow`: the Upcoming rows dated tomorrow. Replace the old case, and turn TestTomorrowStructure into a JXA match test.
- `things deadlines`: open todos and projects with a real deadline, grouped by date.
- `things repeating`: open templates, with their next date and paused state. How the repeat rule reads is left to “Show This Evening, Someday, reminders and repeats as Things does”.
- Add all three to `views`, to MCP list_todos and to `--gui` (map `repeating` too).

### 4. Today
- Add open non-template todos whose deadline is today or earlier, leaving out suppressed ones. The Inbox case is confirmed. Before including Anytime and Someday todos, check across a day change whether Things moves them into Today. Land this only with a JXA Today integration test that covers a real case.

## Coordination

- “Delete dead helpers and move JXA readers into integration tests”'s "two dead view branches" probably include `case "tomorrow"` in db.go:287, which no view reaches today: views in cmd/view.go:15 and mcpserver/server.go:245 lack it. This item adds a Tomorrow view, so “Delete dead helpers and move JXA readers into integration tests” should leave that branch for this item to wire up, not delete it.
- The view list exists twice: cmd/view.go:15 for the CLI and mcpserver/server.go:245 for list_todos, which rejects any other view. This item (Tomorrow, Deadlines, Repeating) and “Order and group Anytime, Someday and Today by area and project” should move it into internal/things, so MCP list_todos accepts every view the CLI has.

## Files

- `internal/things/db.go`
- `internal/things/types.go`
- `internal/things/markdown.go`
- `internal/things/markdown_test.go`
- `internal/things/db_integration_test.go`
- `internal/output/output.go`
- `internal/cmd/view.go`
- `internal/cmd/todo_update.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `README.md`

- [ ] `things upcoming --json` marks every fixed-schedule template `"repeating": true` with an activationDate equal to its next date, and no row has a 4001-01-01 dueDate
- [ ] `things todo show <template>` and get_todo show the next date under `when:` and a blank deadline; `things todo update <template> --deadline 2027-01-01 --dry-run` errors instead of building a URL
- [ ] `things upcoming` and `things upcoming --md` print a `Tomorrow` header and dated day headers, and the ids stay in the same order as JXA Upcoming
- [ ] `things tomorrow --json` returns the same ids, in the same order, as JXA `lists.byName('Tomorrow')`
- [ ] `things deadlines` and `things repeating` work with --json, --md and --gui, and MCP list_todos accepts tomorrow, deadlines and repeating
- [ ] README updated
- [ ] go test ./... passes
