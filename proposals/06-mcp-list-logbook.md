---
when: 
deadline: 
tags: 
list: things-cli
heading: Logbook
---

# Add a read-only MCP list_logbook tool for horizon reviews

Add a read-only `list_logbook` MCP tool that returns a date range of the Logbook as the same Markdown `things logbook --md` prints, notes included, cut at whole days to fit an agent's context. Agents can then answer "what did I finish this week, and how did it go?" over MCP.

Priority 6 of 33 · Effort: M · Depends on: “Return every item in a logbook date range, with exact day bounds”; “Add named horizons to things logbook (last-week, this-month, 30d)”

## Why

The goal is to dump the logbook on different horizons, and how things went lives in the todos' notes. Agents reach Things through `things mcp`, and today they can't read anything Things has logged, so that history is out of their reach.

Horizons are big because notes are big. One real day is larger than what Claude Code shows inline: it saves text results over 50,000 characters to a file and warns past 10,000 tokens (code.claude.com/docs/en/mcp, "MCP output limits and warnings"). So the tool needs a budget.

## Today

- `internal/mcpserver/server.go:245` limits `list_todos` views to inbox, today, upcoming, anytime, someday. `list_todos(view: "logbook")` answers `unknown view "logbook": use one of inbox, today, upcoming, anytime, someday`.
- `include_completed` (server.go:252) only adds items finished after `TMSettings.manualLogDate` (`internal/things/db.go:311-320`), which means not yet logged.
- `Store` (server.go:23-36) has no logbook method. `*things.DB` already has `ListLogbook` (db.go:477) and `internal/cmd/mcp.go:21-25` passes it in as the Store. `output.LogbookMarkdown` is at `internal/output/logbook_markdown.go:48`.
- `ListLogbook` caps at 50 unless `Limit` is negative (db.go:478-481): `things logbook --json --since 2026-11-16` gives 50 of this week's 64.
- Real sizes from `things logbook --md --all`: the last three weeks are 21,151, 65,062 and 8,284 bytes. 2026-11-15 alone is 60,047. Notes are 84,780 of the whole logbook's 94,477 bytes.

## Change

### Input
- `horizon`: a name `things logbook` accepts (“Add named horizons to things logbook (last-week, this-month, 30d)”), or `since`/`until` as YYYY-MM-DD whole local days, using the shared day-bounds helper (“Return every item in a logbook date range, with exact day bounds”).
- `include_notes`, default true.
- With no bound, the default is the last 7 days, today included. Giving `horizon` with `since`/`until`, a bad date, or `since` after `until` is an error.

### Answer
Call `Store.ListLogbook` with `Limit: -1, IncludeProjects: true`, as `--md` does (`internal/cmd/view.go:77-79`). Return two text blocks:
1. A summary line, e.g. `64 finished (59 completed, 5 canceled), 2026-11-16 to 2026-11-22`, plus a truncation note when there is one.
2. `output.LogbookMarkdown` of the returned items, byte for byte what `things logbook --md --all` prints for that range.

### Budget
The budget is 40,000 bytes of Markdown. Add whole days, newest first, and stop before the day that would go over. The newest day always comes back whole, even when it's over budget, and the note says so. Note: `Days before 2026-11-18 left out: call again with until: 2026-11-17, or include_notes: false.`

### Wiring
- Add `ListLogbook(things.LogbookOptions) ([]things.Todo, error)` to `Store`, and to the fake, which filters by Since/Until.
- Add `Now func() time.Time` to `Options` so tests can fix today.
- Annotate the tool `read` (server.go:104). Add a line to `instructions` and to the README MCP table, and add `list_logbook` to `TestListsTools`.
- Item ids stay out, so the Markdown matches the CLI. Project/area/tag filters wait for “Scope the logbook by project, area, tag and status, with area context”.

## Files

- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `README.md`

- [ ] `list_logbook` with no arguments returns the last 7 days, today included, as a summary line plus Logbook Markdown with finished projects and checklists
- [ ] For a range under the budget, the Markdown block matches `things logbook --md --all` for the same range byte for byte
- [ ] A range over 40,000 bytes returns whole days newest first and a note naming the `until` to call with next
- [ ] When the newest day alone is over the budget, it comes back whole with a note that says so
- [ ] `include_notes: false` drops notes and keeps titles, tags, project hashtags and checklists
- [ ] The tool is annotated read-only, and list_todos and the write tools don't change
- [ ] README MCP table and the server instructions list list_logbook (CLAUDE.md needs no change)
- [ ] go test ./... passes, with tests for the default window, the budget cut, an oversize day and an empty range
