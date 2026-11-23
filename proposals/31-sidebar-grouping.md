---
when: 
deadline: 
tags: 
list: things-cli
heading: GUI parity
---

# Order and group Anytime, Someday and Today by area and project

Sort Anytime and Someday as the GUI does, loose todos first and then each area and project in sidebar order, with a header per group. Follow Things' setting to group Today by project or area, and keep todos of Someday projects out of Anytime.

Priority 31 of 33 · Effort: L

## Why

The goal is a CLI that mirrors the Things GUI for agents. Anytime has the right todos in the wrong order and no grouping, so it doesn't read like the list you see in Things. Cultured Code's Anytime article says loose to-dos float to the top and each parent's to-dos follow in sidebar order, that Someday to-dos and projects don't show in Anytime, and that Today can be grouped by project or area in Settings. That setting is on in this database.

## Today

- `db.go:271-272` sorts Anytime by raw `t."index"`, which interleaves containers. `ListTodosWithCompleted` (db.go:343-347, behind MCP `list_todos` with `include_completed`) does the same after `t.status`.
- `./things anytime --json` and JXA `lists.byName('Anytime').toDos()` return the same 19 ids, first different at position 2. JXA puts the 7 loose todos first, then the project's 7, then the area's 5.
- `./things anytime` prints 19 bare lines; `--md` has no `#` lines. output.go:14-90 only breaks on headings and This Evening.
- Project todos carry no area: `a` joins on `t.area` only (db.go:154), so JSON has `areaID` on 5 of the 12 todos that sit in an area.
- `SELECT groupTodayByParent FROM TMSettings` returns 1. Nothing in the repo reads it.
- Someday (db.go:273-279, 348-356) requires `t.project IS NULL`. Todos under a heading have a NULL `t.project` (commit 58bddab; both such rows here), so a someday todo under a heading is listed and one directly in the project is not.
- `compareView` (testhelpers_test.go:36) checks id sets, not order, so the integration test passes.
- Unverified: there is one open project, no Someday project, Someday is empty and Today is empty today, so the parent-state rules and Today order need a GUI check.

## Change

### Order
For Anytime and Someday, both variants, reach the area through the project and sort by container. This reproduced the JXA Anytime order 19/19:

```sql
LEFT JOIN TMArea ga ON ga.uuid = COALESCE(t.area, p.area, hp.area)
ORDER BY COALESCE(p.uuid, hp.uuid, ga.uuid) IS NOT NULL,
         ga.uuid IS NOT NULL, ga."index",
         COALESCE(p.uuid, hp.uuid) IS NOT NULL, COALESCE(p."index", hp."index"),
         h.uuid IS NOT NULL, h."index", t."index"
```

Fill `AreaID`/`AreaName` from `ga` (reuse the fallback if another change added it). With completed items, sort by the group key before status so done items stay in their group.

### Headers
From view.go only (not `todo list`), print a header in text and Markdown when the (area, project) pair changes: `Area`, `Project` or `Area › Project`. Loose todos get none. In Markdown use `###` for the group and `####` for a heading inside it, under `## This Evening`.

### Today
When `groupTodayByParent = 1`, sort Today by `startBucket`, then the group key, then today's order, and print the same headers. Check against the GUI on a day with todos from two containers; JXA may return the ungrouped order.

### Parent state
Anytime drops todos whose project (`COALESCE(p, hp)`) has `start = 2`. Someday lists someday todos whose project isn't itself Someday, plus open undated Someday projects as `isProject` rows. Verify with a throwaway Someday project against JXA. Scheduled projects in Upcoming are out of scope.

## Coordination

- The view list exists twice: cmd/view.go:15 for the CLI and mcpserver/server.go:245 for list_todos, which rejects any other view. “Date repeating todos and add Tomorrow, Deadlines and Repeating views” (Tomorrow, Deadlines, Repeating) and this item should move it into internal/things, so MCP list_todos accepts every view the CLI has.

## Files

- `internal/things/db.go`
- `internal/output/output.go`
- `internal/cmd/view.go`
- `internal/things/testhelpers_test.go`
- `internal/things/db_integration_test.go`
- `internal/mcpserver/server.go`
- `README.md`

- [ ] `things anytime --json` lists the same ids in the same order as JXA `lists.byName('Anytime').toDos()`
- [ ] The Anytime and Someday integration tests compare order, not only id sets
- [ ] `things anytime` and `things anytime --md` print one header per area and project group, with loose todos first and unheaded
- [ ] Project todos in `things anytime --json` carry the project's `areaID` and `areaName`
- [ ] With groupTodayByParent = 1, `things today` groups by project or area as the GUI does; with 0 its output is unchanged
- [ ] A todo in a Someday project is absent from `things anytime`, and the project shows as one `isProject` row in `things someday`
- [ ] README updated
- [ ] go test ./... passes
