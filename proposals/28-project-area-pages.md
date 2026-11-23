---
when: 
deadline: 
tags: 
list: things-cli
heading: GUI parity
---

# Make project show and a new area show mirror the GUI pages

Make `things project show` print the project's open todos under their headings, with progress and a logged count, and add `things area show`. Fix project and area todo order to match the GUI, and add a read-only MCP `get_project`.

Priority 28 of 33 · Effort: L

## Why

Project and area pages are two of the GUI's main pages, and the project is the unit the work-things-project skill runs on.

- Over MCP an agent can't read a project's notes: list_projects has none (internal/mcpserver/server.go:166-171) and `things todo show <project-id>` says "todo not found".
- The skill takes "the first one, in Things' order" from list_todos(project), which uses the query this fixes.
- `todo list --area` on an area holding only a project prints "No todos found."

## Today

- `project show` prints only frontmatter and notes. Text uses `ProjectToMarkdown` (internal/things/markdown.go:60-79), which prints blank `when:`, `deadline:`, `tags:`; `--md` uses another renderer (internal/output/output.go:207-228). `--json` has only `areaName, id, name, notes, status` (internal/things/types.go:54-63).
- Progress is in the database: the open project has `untrashedLeafActionsCount=34`, `openUntrashedLeafActionsCount=7` (7 open, 27 completed). Canceled todos count in the total.
- `ListProjectTodos` sorts by `t."index"` only (internal/things/db.go:370-378). Index orders siblings only (0 appears in 8 containers), so children of two headings can interleave and the printer repeats heading blocks (output.go:33-41). No live project has two headings: reasoned, not reproduced.
- `ListAreaTodos` joins only `t.area` (db.go:397-405); JXA `area.toDos()` also returns the area's project.
- For the area with 8 loose todos the CLI order differs from JXA's. This reproduces JXA 8/8:
```sql
ORDER BY (t.start <> 1), COALESCE(t.startDate, t.rt1_nextInstanceStartDate),
         CASE WHEN t.start <> 1 THEN t.todayIndex END, t."index"
```
- `things area show X` prints area help and exits 0 (internal/cmd/area.go:12-24).
- Integration tests compare these lists as sets, not order (db_integration_test.go:414-520).

## Change

### Project
- Add `AreaID`, creation/modification/stop dates and `Progress {Done, Total}` to `things.Project` (Total = untrashedLeafActionsCount, Done = Total minus openUntrashedLeafActionsCount).
- Order `ListProjectTodos` by `(t.heading IS NOT NULL), h."index", t."index"`; the WithCompleted variant keeps status-first within each heading.
- Load open, untrashed headings by index so empty ones show.
- `project show`, text and `--md` from one renderer: frontmatter with non-empty keys, notes, open todos as `- [ ] Title` under `## Heading` lines, then `27 logged items` (finished, untrashed, stopDate at or before `TMSettings.manualLogDate`). Listing them is “Scope the logbook by project, area, tag and status, with area context”' job.
- `--json`: the existing keys plus `progress`, `loggedCount`, `headings: [{id, name}]`, `todos`.

### Area
- Add `things area show <name|id>` (`--md`, `--json`, `--gui`, `-v`): open loose todos in the order above, then open projects with progress (`Website Redesign  27/34`). JSON: `{id, name, todos, projects}`.
- Use that order in `ListAreaTodos` and its WithCompleted variant.
- Projects before or after loose todos in the GUI is unverified (no area here has both); match JXA `area.toDos()`.

### MCP
- Add read-only `get_project(id)` returning the `project show --md` text.
- Say in list_todos' description that list_projects has an area's projects.

## Coordination

- This item and “Create projects with headings from Markdown, and reopen or copy them” both add a read-only MCP get_project. Keep it in this item, since “Create projects with headings from Markdown, and reopen or copy them” already depends on it, and take it out of “Create projects with headings from Markdown, and reopen or copy them”.
- This item helps the skill directly. SKILL.md step 1 takes "the first one, in Things' order", but ListProjectTodos sorts by t."index" and ignores headings (db.go:371), so the first Ready todo can come from the wrong heading until the order fix lands.

## Files

- `internal/things/types.go`
- `internal/things/db.go`
- `internal/things/markdown.go`
- `internal/output/output.go`
- `internal/cmd/project_show.go`
- `internal/cmd/area.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `internal/things/db_integration_test.go`
- `README.md`
- `CLAUDE.md`

- [ ] `things project show <id>` prints only non-empty frontmatter keys, the notes, open todos under their headings in GUI order (empty headings included), and an `N logged items` line
- [ ] `things project show <id> --json` keeps its current keys and adds areaID, dates, progress {done, total}, loggedCount, headings and todos
- [ ] `things area show <name|id>` lists the area's loose todos in JXA's order, then its open projects with progress; a project-only area shows its project; an unknown area exits non-zero
- [ ] MCP get_project returns the same Markdown as `project show --md`, covered in internal/mcpserver/server_test.go
- [ ] TestProjectTodosMatchGUI and TestAreaTodosMatchGUI compare order, not just sets, and pass with Things running
- [ ] README (project, area and MCP sections) and CLAUDE.md updated
- [ ] go test ./... passes
