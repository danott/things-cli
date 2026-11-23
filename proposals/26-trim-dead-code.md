---
when: 
deadline: 
tags: 
list: things-cli
heading: Focus
---

# Delete dead helpers and move JXA readers into integration tests

Delete helpers left behind by dropped search and older refactors, drop two dead view branches, and move the JXA readers only integration tests use out of the shipping package. The package then shows what the CLI does: SQLite reads, URL scheme and AppleScript writes.

Priority 26 of 33 · Effort: S

## Why

The tool should be focused. Search was dropped in 6e97b36 until it can match the GUI, but its URL builder and SQL query stayed. CLAUDE.md:25 says writes fall back to JXA (`osascript -l JavaScript`). In fact every write runs AppleScript through `osascript -e`, and JXA runs only in integration tests. The logbook is the main workflow, yet its integration test covers a branch `things logbook` never calls.

## Today

- No callers: `things.Search` (urlscheme.go:242), `DB.SearchTodos` (db.go:761; only db_integration_test.go:591), `output.ViewNameToListName` (output.go:285), `ParsedChecklistItemsFromMarkdown` (markdown.go:237), `type List` (types.go:82).
- `ShowList` (urlscheme.go:235) copies `ShowItem`; its one caller is view.go:53.
- `DB.ListTodos`'s `"tomorrow"` case (db.go:287) is unreachable (not in view.go:15 or server.go:245). It also matches `startDate` only, unlike Upcoming (db.go:261), so it skips repeating todos.
- The `"logbook"` case (db.go:280, LIMIT 50) is not what `things logbook` runs (view.go:80 calls `ListLogbook`). Only `things logbook -i` reaches it, via interactive.go:71 and db.go:358. TestLogbookMatchesGUI (db_integration_test.go:68) tests it; no test calls `ListLogbook`.
- jxa.go: `ListTodos`, `ListProjects`, `ListTags` have no callers. `ListProjectTodos`, `ListAreaTodos`, `ListTagTodos`, `GetTodo`, `GetProject` are called only from db_integration_test.go. Every write helper uses `RunAppleScript` (jxa.go:48).
- `gofmt -l .` lists only internal/things/testhelpers_test.go.

## Change

### Delete
- `things.Search`; `ShowList` (view.go:53 uses `ShowItem`); `DB.SearchTodos` with `TestSearchTodosStructure` and that file's `strings` import; `ViewNameToListName`; `ParsedChecklistItemsFromMarkdown`; `type List`.
- The `"tomorrow"` case and `TestTomorrowStructure`. “Date repeating todos and add Tomorrow, Deadlines and Repeating views” rebuilds Tomorrow; “Add things find, grouped like the GUI's Quick Find” can add back a search URL builder.
- The `"logbook"` case. If internal/interactive still exists, first give `things logbook -i` its own loader in view.go:

```go
loader := func() ([]things.Todo, error) { return db.ListLogbook(opts) }
return interactive.RunWithLoader(db, name, name, loader, authToken, cfg.Actions, "")
```

- Keep `DB.GetArea` (db.go:725). Nothing calls it, but “Make project show and a new area show mirror the GUI pages” and “Resolve titles and ids one way in every command; refuse ambiguity” need an area lookup.

### Move JXA into the integration tests
- Move `RunJXA`, `RunJXAWithTimeout`, the five readers above and their scripts into internal/things/jxa_helpers_test.go under `//go:build integration`. Move `listProjectsScript` and `listTagsScript` (db_integration_test.go:107, :610) there too.
- Delete `ListTodos`, `ListProjects`, `ListTags`, `listTodosScript` and the then-empty jxa_scripts.go. Rename jxa.go to applescript.go.

### Tests and docs
- Point TestLogbookMatchesGUI at `db.ListLogbook(LogbookOptions{IncludeProjects: true})`, keeping its status and order checks. Day bounds belong to “Return every item in a logbook date range, with exact day bounds”.
- gofmt testhelpers_test.go; drop CLAUDE.md's "Some files aren't gofmt-clean" caveat.
- CLAUDE.md:14, :25, :35 and README.md:3: writes use AppleScript (`osascript -e`); JXA is only test ground truth.

A scratch copy with all of this applied passes build, vet (with and without `-tags=integration`) and `go test ./...`.

## Coordination

- This item's "two dead view branches" probably include `case "tomorrow"` in db.go:287, which no view reaches today: views in cmd/view.go:15 and mcpserver/server.go:245 lack it. “Date repeating todos and add Tomorrow, Deadlines and Repeating views” adds a Tomorrow view, so this item should leave that branch for “Date repeating todos and add Tomorrow, Deadlines and Repeating views” to wire up, not delete it.
- “Fix docs drift, report the build version, and drop stale files” and “Remove the TUI and its custom-action config, keeping Log Completed” both edit CLAUDE.md's package layout. I moved hygiene early because every queued agent reads CLAUDE.md, and its internal/tui line is wrong. “Remove the TUI and its custom-action config, keeping Log Completed” then deletes the line. `gofmt -l .` lists only internal/things/testhelpers_test.go. Hygiene can gofmt that file and drop CLAUDE.md's "Some files aren't gofmt-clean" caveat, after this item if that item moves the JXA readers into the same test files.
- “Add things find, grouped like the GUI's Quick Find” should write its own query rather than revive db.SearchTodos (db.go:761), which this item deletes.

## Files

- `internal/things/urlscheme.go`
- `internal/cmd/view.go`
- `internal/things/db.go`
- `internal/output/output.go`
- `internal/things/markdown.go`
- `internal/things/types.go`
- `internal/things/jxa.go`
- `internal/things/applescript.go`
- `internal/things/jxa_scripts.go`
- `internal/things/jxa_helpers_test.go`
- `internal/things/db_integration_test.go`
- `internal/things/testhelpers_test.go`
- `CLAUDE.md`
- `README.md`

- [ ] `grep -rnE "ShowList|SearchTodos|ViewNameToListName|ParsedChecklistItemsFromMarkdown|func Search\(|type List struct" internal` prints nothing
- [ ] `DB.ListTodos` has no "logbook" or "tomorrow" case, and `things logbook -i` still opens the logbook (unless the TUI has been removed)
- [ ] No non-test file in internal/things runs `osascript -l JavaScript`; jxa.go and jxa_scripts.go are gone and applescript.go holds the AppleScript helpers
- [ ] TestLogbookMatchesGUI calls `db.ListLogbook`
- [ ] `gofmt -l .` prints nothing
- [ ] `go build ./... && go vet ./... && go vet -tags=integration ./internal/things/ && go test ./...` passes
- [ ] README and CLAUDE.md updated: writes described as AppleScript via `osascript -e`, JXA as integration-test ground truth
