---
when: 
deadline: 
tags: 
list: things-cli
heading: Logbook
---

# Scope the logbook by project, area, tag and status, with area context

Add --project, --area, --tag and --status to `things logbook` and apply them in SQL, so a review can cover one slice of finished work. In --md, give area-only todos and finished projects their area as the list hashtag.

Priority 12 of 33 · Effort: M

## Why

Most reviews cover one slice: one project this week, an area this month, or only what got done rather than what was dropped. Today an agent has to dump everything and filter it afterwards. It can't filter by area at all, because a todo in a project has no area of its own. The Markdown export also leaves off the list for items filed in an area, so that context is lost once the file goes into Logbook.

## Today

- `things logbook` takes only `--limit`, `--offset`, `--all`, `--since` and `--until` (internal/cmd/view.go:123-129). `ListLogbook` filters by stopDate and nothing else (internal/things/db.go:477-542).
- A todo's area comes only from its own `t.area` (db.go:154). In this database, one area has 0 finished todos filed in it directly, but 41 in its projects plus 2 finished projects. Matching `a.uuid` the way `todo list --area` does (db.go:398) finds none of those 41 todos.
- `todo list --tag` puts the tag match in the WHERE clause, on the joined tag rows (db.go:425), so `GROUP_CONCAT` keeps only the matched tag. A logbook tag filter shouldn't copy that. Unverified on real data, because no todo here has two tags.
- `logbookItemLine` adds only `Hashtag(t.ProjectName)` (internal/output/logbook_markdown.go:105). In `things logbook --md --all`, 150 of 191 items end without a list hashtag. That includes 51 area-only todos and 2 finished projects whose area `listFinishedProjects` already reads (db.go:586-591). `todoListName` already treats a todo's list as its project, or its area when there's no project (internal/things/markdown.go:81-87).

## Change

### Filters

Add `ProjectID`, `AreaID`, `TagID` and `Status` to `LogbookOptions` (internal/things/types.go:44). Add `--project`, `--area`, `--tag` (title or ID) and `--status completed|canceled` to `things logbook`. They combine with each other and with the date flags. Resolve each name before querying, with `GetProject`, `GetArea`, a new tag lookup, or “Resolve titles and ids one way in every command; refuse ambiguity”'s resolver if that has landed. An unknown name should give an error, not an empty logbook.

Add these todo predicates to the existing filter:

```sql
AND COALESCE(p.uuid, hp.uuid) = ?          -- project, incl. under a heading
AND COALESCE(t.area, p.area, hp.area) = ?  -- area, or the project's area
AND EXISTS (SELECT 1 FROM TMTaskTag x
            WHERE x.tasks = t.uuid AND x.tags = ?)  -- keeps all tags
AND t.status = ?                           -- 3 completed, 2 canceled
```

`listFinishedProjects` (db.go:545) reuses the date filter, so it needs its own scope predicates: `--project` keeps only that project, `--area` matches `t.area`, `--tag` matches the project's own tags and `--status` matches its status.

If MCP `list_logbook` (“Add a read-only MCP list_logbook tool for horizon reviews”) exists when this lands, give it the same four parameters.

### Area as the list hashtag

In `logbookItemLine`, tag the project, or the area when there's no project. A finished project gets its area. Logbook's importer reads any trailing hashtag as a tag (MarkdownImporter.swift:141-149), and its README already says the list is the last hashtag, so Logbook needs no change. Update the rule in the doc comment (logbook_markdown.go:33-34), the README example and `TestLogbookMarkdown`.

## Coordination

- “Share one tag-aware list filter between the CLI and MCP list_todos” and this item both add SQL tag filtering. This item should use the shared tag clause; if it lands first, it creates that clause where “Share one tag-aware list filter between the CLI and MCP list_todos” can pick it up. Both should take a UUID from “Resolve titles and ids one way in every command; refuse ambiguity”. Today ListProjectTodos matches `p.title = ?` (db.go:371), so two projects with the same name have their todos merged.

## Files

- `internal/cmd/view.go`
- `internal/things/types.go`
- `internal/things/db.go`
- `internal/output/logbook_markdown.go`
- `internal/output/logbook_markdown_test.go`
- `README.md`
- `internal/mcpserver/server.go`

- [ ] `things logbook --area <A> --all --json` includes todos in A's projects, not only todos filed directly in A
- [ ] `things logbook --project <P> --md --all` lists only P's todos, including those under headings, plus P itself when P is finished
- [ ] `things logbook --tag <T> --json` keeps each item's full tag list
- [ ] `things logbook --status canceled --all` lists only canceled items
- [ ] `--project`, `--area` or `--tag` with an unknown name exits non-zero with a not-found error
- [ ] In `things logbook --md`, area-only todos and finished projects in an area end with the area's hashtag, and TestLogbookMarkdown covers both
- [ ] README (logbook flags and Markdown example) and the logbook_markdown.go doc comment are updated
- [ ] go test ./... passes
