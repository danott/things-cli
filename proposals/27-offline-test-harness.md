---
when: 
deadline: 
tags: 
list: things-cli
heading: Correctness
---

# Test the SQL views and CLI commands without Things running

Build a Things database fixture from the real schema and add test seams to internal/cmd, so views, the logbook and commands run under `go test ./...` without Things.

Priority 27 of 33 · Effort: L

## Why

Agents will implement these to-dos one at a time, and most change queries or output (logbook ranges, This Evening, Trash, sidebar order). The only SQL check today needs Things running and compares against live data, so an agent can't show a change works or that nothing else moved. A command test that forgot --dry-run would open a real things:/// URL; the harness has to make that impossible.

## Today

- `go test ./...`: no test files in internal/cmd, config, editor or interactive. internal/output tests only the logbook Markdown.
- View queries are tested only in internal/things/db_integration_test.go, behind `//go:build integration`.
- `OpenDB` (db.go:26) always uses `FindDBPath`; nothing opens another file.
- internal/cmd writes with fmt.Print or os.Stdout 58 times in 20 files, never cmd.OutOrStdout().
- `getDB` caches a package `db` (root.go:18-27). PersistentPostRun closes it but leaves it set (root.go:44-48), so a second command in one process gets a closed handle.
- Writes shell out to `open` and `osascript` (urlscheme.go:71-85, jxa.go:19-60).

Checked in a scratch copy: the live `.schema` (18 tables, 24 indexes, databaseVersion 29) loads into an empty file once the `sqlite_sequence` line is dropped, and the unchanged `ListTodos` returns Today, Inbox, Anytime and Logbook rows and hides a todo in a trashed project. Rows need Things' non-null values: a NULL `notes` fails scanTodos with `converting NULL to string is unsupported`.

## Change

### Fixture
- Add `things.OpenDBAt(path)`; `OpenDB` calls it with `FindDBPath()`.
- Add `internal/things/thingstest`, importing only database/sql and the driver so `package things` tests can use it. It embeds `testdata/schema.sql` (the real schema minus `sqlite_sequence`, with a note on regenerating it). `thingstest.New(t)` creates the file in t.TempDir(). Insert helpers for tasks, areas, tags, task tags, checklist items and TMSettings fill Things' defaults ('' notes, 0 index). `thingstest.Date(t)` packs a date. Views read time.Now() (db.go:242), so seed dates relative to today.

### SQL tests
Table tests in internal/things for each ListTodos and ListTodosWithCompleted view (Today morning then evening, Someday, Upcoming with a repeating template, todos in a trashed project or heading), ListLogbook since/until/limit, GetTodo by id and title, and the project, area and tag lists.

### Output goldens
internal/output/output_test.go with golden files for the todo, project, area and tag printers in text, Markdown and JSON, refreshed with `-update`.

### Command tests
- `var openDB = things.OpenDB` in root.go; set `db = nil` after closing.
- Write through cmd.OutOrStdout() and ErrOrStderr().
- A helper runs `NewRootCmd` with SetArgs and SetOut against a fixture, passes `--auth-token test`, and puts a temp dir first on PATH whose `open`, `osascript` and `security` stubs only log their arguments. No test reaches Things or the Keychain, and tests can assert the URL the real path opens.
- Cover each view with --json, `todo show`, and the URL or AppleScript of each write, including `todo update <id> --edit` with EDITOR=true.

Skip internal/interactive and internal/config. Bug regressions ship with their fixes (“Print the This Evening header only in the Today view”, “Resolve titles and ids one way in every command; refuse ambiguity”); this pins what is right today.

## Files

- `internal/things/db.go`
- `internal/things/thingstest/thingstest.go`
- `internal/things/thingstest/testdata/schema.sql`
- `internal/things/db_test.go`
- `internal/output/output.go`
- `internal/output/output_test.go`
- `internal/output/testdata/`
- `internal/cmd/root.go`
- `internal/cmd/cmd_test.go`
- `internal/cmd/*.go`
- `CLAUDE.md`

- [ ] `thingstest.New(t)` builds a database from the embedded real schema in t.TempDir(), and `things.OpenDBAt` opens it read-only
- [ ] `go test ./internal/things/` covers every ListTodos view, ListLogbook since/until/limit and GetTodo by id and title with no build tag and Things quit
- [ ] internal/output/output_test.go has golden tests for the todo, project, area and tag printers, refreshed with `-update`
- [ ] internal/cmd tests run each view with --json and check the URL or AppleScript of each write, with stub `open`, `osascript` and `security` on PATH
- [ ] `grep -n 'os.Stdout\|fmt.Print' internal/cmd/*.go` prints nothing
- [ ] Two commands run in one test process without a closed-database error
- [ ] CLAUDE.md Testing section explains the fixture and how to seed rows
- [ ] go test ./... passes
