---
when: 
deadline: 
tags: 
list: things-cli
heading: Correctness
---

# Resolve titles and ids one way in every command; refuse ambiguity

Give todos and projects one resolver that takes a title or id, prefers the live item, and refuses ambiguous or unknown names. Use it in every command and MCP tool that takes one, and pass the resolved UUID to the URL scheme and AppleScript.

Priority 8 of 33 · Effort: M

## Why

Commit b7bb4b5 promised that "humans and agents address todos by title or UUID". Today only some reads do it, and they pick an arbitrary row. Repeating todos share one title across a hidden template and every past instance, so a title usually lands on an old logged copy. Writes take the raw argument as an id, so a title fails, or is lost with exit 0 when it goes through the URL scheme. An unknown project name returns an empty list, which the skill reads as "queue empty, stop". An agent can't tell a mistake from a real answer.

## Today

- `GetTodo` (internal/things/db.go:451-472) matches `t.uuid = ? OR t.title = ?` with no ORDER BY and returns `todos[0]`. It doesn't skip repeating templates.
- In the DB, 19 titles are shared by more than one non-trashed todo. 18 of them include a template, which has status 0. With one 22-copy title, `todo show "<title>" --json` returned a copy completed 2026-11-11 while an open instance exists.
- `todo update <title> --edit` reads by title (todo_update.go:33), then sends `args[0]` as the JSON id (:47). A dry run with `EDITOR=true` gave a payload whose `id` equals the title.
- complete/cancel/delete/incomplete/duplicate (todo_complete.go:21,40,55,70; todo_duplicate.go:27) and project update/complete/cancel/delete pass `args[0]` straight through.
- MCP `update()` (internal/mcpserver/server.go:551-557) returns early when `done(current)`. So `complete_todo` given a repeating title finds a completed copy and reports success without writing. This comes from reading the code, not from a run.
- `GetProject` (db.go:677-700) has no trashed filter. Both trashed projects show `"status":"open"`.

```
$ ./things todo complete "Some title" --dry-run
AppleScript: set status of to do id "Some title" to completed
$ ./things project show "Some project" --gui --dry-run
things:///show?id=Some%20project
$ ./things todo list --project no-such-project-xyz; echo $?
No todos found.
0
```

MCP `list_todos(project: "Ottonomous", tag: "Ready")` returns `{"todos":[]}`. That is the skill's example name (SKILL.md:3,16,74), and it is one letter off the only open project. The test fake returns every todo for any project (server_test.go:140), so tests can't catch this.

## Change

### Todos
Make `GetTodo(titleOrID)` the resolver:
1. An exact UUID wins. It keeps today's trash rule.
2. Otherwise match the exact title among non-trashed todos where `rt1_recurrenceRule IS NULL`, in tiers: open first, then finished with `stopDate > TMSettings.manualLogDate`, then the rest. Stop at the first tier that has matches.
3. If that tier has more than one match, fail: `"X" matches 2 open todos: <id> (Project Y), <id> (Today); pass an id`. List at most 5.
4. If nothing matches, fail with `no todo titled "X"`. Add `did you mean "Y"?` when an open todo matches case-insensitively or within edit distance 2.

Put the tier choice in a pure function, so it can be tested without a database.

### Projects, areas, tags
- `GetProject` uses the same rules and skips trashed projects.
- `ResolveArea` reuses `GetArea` (db.go:725, no callers today), but errors on duplicate names.
- Add `ResolveTag`.

### Callers
- todo update (both paths), complete, cancel, incomplete, delete, duplicate: resolve first, then pass `todo.ID`.
- project show (including `--gui`), update, complete, cancel, delete: resolve first, then pass `project.ID`.
- `todo list --project/--area/--tag`: resolve first, query by UUID, and exit 1 on an unknown name. A known project with nothing in it still prints "No todos found."
- Resolve before the `--dry-run` print, so the dry run shows the real id.
- MCP `list_todos`: resolve `project`, `area` and `tag` through new Store methods and return tool errors. Make the fake reject unknown names.

### Out of scope
- area and tag rename/delete: AppleScript already addresses those by name (jxa.go:186-220).
- `--list` and `--heading`: the URL scheme resolves those names itself.
- Tag narrowing: that is “Share one tag-aware list filter between the CLI and MCP list_todos”.
- How Trash items open: that is “Make Trash match the GUI: projects, no cap, openable items, empty”.

### Docs
- Name the argument `<title_or_id>` in every Use string and in README.md:190-237.
- Add a step to SKILL.md: if `list_todos` returns an error, report it and stop. An error is not an empty queue.

## Coordination

- “Share one tag-aware list filter between the CLI and MCP list_todos” and “Scope the logbook by project, area, tag and status, with area context” both add SQL tag filtering. “Scope the logbook by project, area, tag and status, with area context” should use the shared tag clause; if it lands first, it creates that clause where “Share one tag-aware list filter between the CLI and MCP list_todos” can pick it up. Both should take a UUID from this item. Today ListProjectTodos matches `p.title = ?` (db.go:371), so two projects with the same name have their todos merged.

## Files

- `internal/things/db.go`
- `internal/cmd/todo_update.go`
- `internal/cmd/todo_complete.go`
- `internal/cmd/todo_duplicate.go`
- `internal/cmd/todo_list.go`
- `internal/cmd/project_show.go`
- `internal/cmd/project_update.go`
- `internal/cmd/project_complete.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `skills/work-things-project/SKILL.md`
- `README.md`

- [ ] With `EDITOR=true`, `things todo update "<title>" --edit --dry-run` sends the todo's UUID as the JSON `id`
- [ ] `things todo show "<repeating title>"` and `todo complete "<repeating title>" --dry-run` both name the open instance, not a template or a logged copy
- [ ] A title matching two open todos exits 1, lists both ids, and opens nothing
- [ ] `things todo list --project no-such-project` exits 1 with a not-found message, a near-miss name gets a did-you-mean, and MCP `list_todos` returns a tool error for both
- [ ] `things project show "<title>" --gui --dry-run` prints `things:///show?id=<uuid>`, and a trashed project no longer shows as open
- [ ] Unit tests cover the tiers (template plus logged copies plus one open instance, two open, finished but not logged) and an unknown MCP project; go test ./... passes
- [ ] Use strings, README and SKILL.md updated
