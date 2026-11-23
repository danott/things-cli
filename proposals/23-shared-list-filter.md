---
when: 
deadline: 
tags: 
list: things-cli
heading: Agents & MCP
---

# Share one tag-aware list filter between the CLI and MCP list_todos

Put the tag and include-completed filters in one SQL query that `todo list`, the views and MCP `list_todos` all call. Tag filters then keep every tag, accept an id, and combine with any view, project or area.

Priority 23 of 33 · Effort: M

## Why

The work-things-project skill picks work with `list_todos(project, tag: "Ready")` (SKILL.md:32), but the CLI refuses that query, so nobody can check the queue from a shell.

Agents read tags from list output. A filtered list that drops a todo's other tags, or a tag id that silently matches nothing, misleads them.

Each list query exists twice, so every fix has to be made twice.

## Today

### Tag filters drop the other tags
`ListTagTodos` filters on the join that feeds `GROUP_CONCAT(tag.title)` (internal/things/db.go:150, 425, 438). On a fixture with one todo tagged Ready and Work:
```
no filter:           t1|Ready,Work
ListTagTodos query:  t1|Ready
EXISTS subquery:     t1|Ready,Work
```

### MCP tag by id returns nothing
internal/mcpserver/server.go:302-305 filters again in Go, comparing the argument with tag names. On the real database `list_todos(tag: <id>)` gives `{"todos":[]}`; by name it gives 1 todo, as does `things todo list --tag <id>`.

### The CLI can't combine filters
- `todo list --project x --tag y`: "only one of --project, --area, or --tag may be specified" (internal/cmd/todo_list.go:35-37, README.md:132).
- `things today --tag x`: "unknown flag" (internal/cmd/view.go:114-129).
- No `--include-completed`; only `-i` loads the completed twins (todo_list.go:69-84).

### Twins
db.go:303-448 pairs four list methods with `*WithCompleted` twins; `mcpserver.Store` has 12 methods (server.go:23-36) and a `pick` closure (277-296).

## Change

In internal/things:
```go
type TodoQuery struct {
	View, Project, Area string // at most one
	Tag                 string // narrows them, or stands alone
	IncludeCompleted    bool
}
func (q TodoQuery) Validate() error
func (d *DB) Todos(q TodoQuery) ([]Todo, error)
```
`Todos` builds one statement on `todosQuery`: the scope predicate and ORDER BY (each view's current one), a status clause, and
```sql
AND EXISTS (SELECT 1 FROM TMTaskTag x JOIN TMTag y ON y.uuid = x.tags
            WHERE x.tasks = t.uuid AND (y.uuid = ? OR y.title = ?))
```
Status is `t.status = 0`, or with `IncludeCompleted` the not-yet-logged window (db.go:318-321) sorted open first, as now. Keep upcoming's narrower completed branch (db.go:335-336). `Validate` holds the rules in server.go:260-271.

Then:
- Replace the eight list methods with `Todos`; trash and the today halves become views of it.
- `mcpserver.Store` takes `Todos(things.TodoQuery)`; `listTodos` drops `pick` and the Go tag filter.
- `todo list` takes `--tag` with `--project` or `--area`, plus `--include-completed`. Inbox, today, upcoming, anytime and someday get both flags. Logbook tags stay with “Scope the logbook by project, area, tag and status, with area context”, which should reuse the tag clause.
- Test without Things: wrap an in-memory SQLite in `DB` (db.go:21-23), or use “Test the SQL views and CLI commands without Things running”'s fixture. A two-tag todo, found by tag name and id, alone and in its project, keeps both tags; include-completed adds a todo stopped after `manualLogDate`, not one before. The MCP fake records the `TodoQuery` it gets.

Out of scope: parent tags and inherited project or area tags (this database has no child tags; GUI behaviour unverified).

## Coordination

- This item and “Scope the logbook by project, area, tag and status, with area context” both add SQL tag filtering. “Scope the logbook by project, area, tag and status, with area context” should use the shared tag clause; if it lands first, it creates that clause where this item can pick it up. Both should take a UUID from “Resolve titles and ids one way in every command; refuse ambiguity”. Today ListProjectTodos matches `p.title = ?` (db.go:371), so two projects with the same name have their todos merged.

## Files

- `internal/things/db.go`
- `internal/things/types.go`
- `internal/things/db_integration_test.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `internal/cmd/todo_list.go`
- `internal/cmd/view.go`
- `internal/interactive/interactive.go`
- `README.md`

- [ ] `things todo list --project things-cli --tag Ready --json` lists only Ready todos, each with all of its tags
- [ ] MCP `list_todos(tag: <tag id>)` returns the same todos as `list_todos(tag: <tag name>)`
- [ ] `things today --tag <name>` and `things anytime --include-completed` work; `todo list --project X --area Y` still errors
- [ ] db.go has no `*WithCompleted` methods; mcpserver.Store has no per-scope list methods and server.go no `pick`
- [ ] A unit test that runs without Things covers a two-tag todo filtered by name and by id, alone and within its project
- [ ] README and CLAUDE.md updated where they describe list filters (README.md:132)
- [ ] go test ./... passes
