---
when: 
deadline: 
tags: 
list: things-cli
heading: GUI parity
---

# Add things find, grouped like the GUI's Quick Find

Add `things find <query>` and a read-only MCP `find` tool. Like Quick Find, they match names first, return results grouped as lists, areas, projects, tags and to-dos, and search notes, checklists and the Logbook with `--deep`. Agents can then find something by part of its name without listing several views and filtering the results themselves.

Priority 33 of 33 · Effort: M

## Why

- In the GUI you get to most places with Quick Find: you type a few letters and pick a list, area, project, tag or to-do. A CLI that mirrors the GUI for agents needs the same thing.
- Search was dropped because it didn't feel like the app (6e97b36). The fix is to copy Quick Find's shape: the same groups, and the same two steps. The first step matches names. The second step, Continue Search, adds notes, checklists and completed Logbook items (Cultured Code's Quick Find article, 2803584). A plain SQL grep doesn't feel like the app.
- With `--deep`, find also searches logged items. That fits the habit of writing how things went in the to-do itself.

## Today

- Nothing finds an item by part of its name. `todo show`, `--project`, `--area` and `--tag` match only an exact title or id (db.go:452, 371, 398, 726).
- The MCP server only has list and get tools (server.go:109-157). To find "the to-do about X", an agent has to list views and filter the results itself.
- `SearchTodos` (db.go:760-770) is left over. It matches open to-dos only, with `LIKE` on the title and notes, sorts by modification date and stops at 50. Only db_integration_test.go:591 calls it.
- `things.Search` (urlscheme.go:242) builds `things:///search?query=` and nothing calls it. The URL scheme docs still list `search` with a `query` parameter.
- Commit 6e97b36 removed `things search`. That command only opened the app's search window and never read SQLite.
- SQLite `LIKE` ignores case only for ASCII letters and doesn't ignore accents:

```
sqlite3 -readonly ... "SELECT 'É' LIKE 'é', 'E' LIKE 'e', 'é' LIKE 'e'"
0|1|0
```

## Change

```
things find <query> [--deep] [--gui] [--json]
```

- Groups print in this order: Lists, Areas, Projects, Tags, To-Dos. The article doesn't give the popover's order, so check it in the app and match it.
- Lists come from `views` (view.go:15). Views added later, such as those from “Date repeating todos and add Tomorrow, Deadlines and Repeating views”, then appear on their own.
- The first pass matches names only: open projects and open to-dos (status 0), and every area and tag. Leave out anything in the Trash by reusing `todoInTrash` (db.go:164).
- `--deep` does what Continue Search does. It adds a last group, `more`, with to-dos and projects whose notes or checklist items match, plus completed and canceled ones. Each result says what matched: `name`, `notes` or `checklist`.
- Read the rows from SQLite and match in Go, because `LIKE` can't ignore accents. Use a case-insensitive substring match after removing diacritics (golang.org/x/text). Put the matcher in a pure function with unit tests. The article's examples ("tod…" for Today) show case doesn't matter. Whether the app ignores accents is unverified.
- Within a group, keep Things' own `index` order. Don't add a relevance score.
- `--gui` opens the app's search window through the existing `things.Search`, the same way the views' `--gui` flag does. It honours `--dry-run`.
- With `--json`, print `{"lists":[],"areas":[],"projects":[],"tags":[],"todos":[],"more":[]}`. Give every item its id, and print `[]` rather than `null` for an empty group.
- Add a read-only MCP `find(query, deep?)` tool that returns the same JSON. This needs a `Find` method on `Store` (server.go:23) and on the fake store used in the tests. Add the tool to the README's MCP table.
- Replace `SearchTodos` and its integration test with the new query. If “Delete dead helpers and move JXA readers into integration tests” has already removed `SearchTodos` and `things.Search`, write them again here.

## Coordination

- This item should write its own query rather than revive db.SearchTodos (db.go:761), which “Delete dead helpers and move JXA readers into integration tests” deletes.

## Files

- `internal/cmd/find.go`
- `internal/cmd/root.go`
- `internal/things/find.go`
- `internal/things/find_test.go`
- `internal/things/db.go`
- `internal/things/db_integration_test.go`
- `internal/things/urlscheme.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `README.md`
- `go.mod`

- [ ] `things find <query>` prints Lists, Areas, Projects, Tags and To-Dos groups that match names only, with nothing from the Trash
- [ ] `things find <query> --deep` adds note, checklist, completed and canceled matches, and each one says what matched
- [ ] Unit tests show the matcher ignores case and accents ("cafe" finds "Café")
- [ ] `things find <query> --gui --dry-run` prints `things:///search?query=...`
- [ ] `--json` prints every group as an array (`[]` when empty), and MCP `find` returns the same shape, with a test against the fake Store
- [ ] Group order and three sample queries (a list name, the start of an area name, a fragment from mid-word) are checked against Quick Find in the app, and the README notes any difference
- [ ] `SearchTodos` is replaced and no search helper is left without a caller
- [ ] README command section and MCP table updated; go test ./... passes
