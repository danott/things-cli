# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Run

```bash
go build -o things .               # build binary
go run . <subcommand>               # run without building
go test ./...                       # run unit tests
go test -tags=integration -v ./internal/things/  # integration tests (requires Things 3 running)
```

The binary requires macOS — it reads the Things 3 SQLite database and writes through `open` (URL scheme) and `osascript -e` (AppleScript).

CGO is required (`CGO_ENABLED=1`) because of the `mattn/go-sqlite3` dependency.

Keep `gofmt -l .` empty.

## Architecture

Three write/read paths, chosen deliberately:

- **URL scheme** (`things:///` via `open -g`): preferred write path. Fast, officially supported by Things. Built in `internal/things/urlscheme.go`.
- **AppleScript** (`osascript -e`): fallback for what the URL scheme can't do or needs a token for: area and tag CRUD, delete, CLI complete/cancel (no token needed) and log completed. Built in `internal/things/applescript.go`, where each builder returns the script so `--dry-run` prints exactly what runs.
- **JXA** (`osascript -l JavaScript`): one write, `todo/project complete|cancel --note/--completed-at` (`finish.go`), because it sets a date reliably; otherwise only the integration tests use it, as ground truth for the SQLite reads (`jxa_helpers_test.go`).
- **SQLite** (read-only, `~7ms`): all reads. Never written to. The database lives in `~/Library/Group Containers/JLMPQHK86H.com.culturedcode.ThingsMac`. Built in `internal/things/db.go`.

**Auth token** resolution order: `--auth-token` flag > `THINGS_AUTH_TOKEN` env > macOS Keychain > the Things database (`TMSettings.uriSchemeAuthenticationToken`), so most setups need no step. Managed in `internal/things/auth.go`.

**Logbook horizons** (`last-week`, `30d`, `2026-10`, …) resolve in `internal/things/horizon.go` to half-open ranges of local days; the week start comes from the user's calendar (`calendar_darwin.go`).

**Timestamps:** `creationDate`, `userModificationDate`, `stopDate` and `TMSettings.manualLogDate` are Unix seconds, not Core Data's 2001-based seconds (`unixToTime` in `db.go`). `startDate` and `deadline` use Things' packed date encoding (`decodeThingsDate`). To check a query against real data, open the database read-only: `sqlite3 -readonly "file:$DB?mode=ro"`.

## Package layout

- `internal/cmd/` — Cobra command tree. One file per subcommand. `root.go` wires everything together.
- `internal/things/` — Core domain: DB reads, URL scheme builder, AppleScript builders, auth, types, markdown parsing.
- `internal/output/` — Shared formatting: text, JSON, Markdown and Logbook Markdown.
- `internal/editor/` — Opens `$EDITOR` on a temp file for `--edit`.
- `internal/mcpserver/` — MCP server behind `things mcp` (stdio). Reads from the DB, writes through the URL scheme, and waits for each write to appear in the DB before answering (`things.Applier` in `apply.go`, shared with the CLI's write commands, which wait unless `--no-wait`). Tests use a fake Store that applies the opened URLs.
- The MCP host needs Automation access to Things for `move_todo` to the Inbox, its one AppleScript write.
- `skills/things/` — the agent skill that ships with the CLI: the todo document, the MCP tools and the CLI. `skills/skills.go` embeds it, and `things skill install` / `things setup claude` (`internal/cmd/skill.go`, `setup.go`) write it out, so it always matches the binary. `internal/mcpserver/docs_test.go` checks the skill, the README's MCP table and the server instructions against the registered tools and frontmatter, and `internal/cmd/skill_test.go` checks every `things …` command the skill shows, so update them with the server and the command tree.

## Using the CLI to manage Things

The CLI can manage its own task tracking in Things. Common operations:

```bash
# Find a todo
go run . todo list --project "things-cli"
go run . today

# Show a todo with checklist items
go run . todo show <id> --json

# Complete a todo, with how it went and when, if not now
go run . todo complete <id> --note "How it went: ..." --completed-at yesterday

# Add a paragraph to its notes (- reads stdin)
go run . todo note <id> "How it went: ..."

# Tick checklist items: edit the document and write it back (see below)
go run . todo show <id> > /tmp/t.md && go run . todo update <id> --file /tmp/t.md
```

### Completing checklist items

Edit the todo's Markdown document and write it back. Only what changed is sent:

```bash
go run . todo show <id> > /tmp/t.md
# tick items: change `- [ ]` to `- [x]` (or `- [-]` to cancel)
go run . todo update <id> --file /tmp/t.md --dry-run   # preview; the token shows as REDACTED
go run . todo update <id> --file /tmp/t.md
```

Key details:
- Things can't change one checklist item, so editing any item re-sends the whole checklist; every item gets a new id and ticked ones are re-dated
- `--file -` reads the document from stdin; `todo add --file` creates a todo from a document without `id:`
- Use `--dry-run` to preview without executing; it prints the auth token as `REDACTED`, so the preview is safe to share
- `things json --file` still takes raw Things JSON for anything the document can't express

## Logbook Markdown

`things logbook --md` (`internal/output/logbook_markdown.go`) writes the same Markdown as the Logbook app for Apple Reminders (`~/Developer/Logbook`), whose importer reads it back. Its rules are in the file's doc comment and both READMEs. Change Logbook's `MarkdownExporter`, `MarkdownImporter` and this file together, and keep the tests in `logbook_markdown_test.go` in step with Logbook's `Tests/main.swift`.

## Testing

`go test ./...` needs no Things and no Keychain:

- `internal/things/thingstest` builds a database from the real schema (`testdata/schema.sql`, regenerated with `sqlite3 -readonly "file:$DB?mode=ro" .schema | grep -v sqlite_sequence`). `thingstest.New(t)` gives an empty one; `Task`, `Area`, `Tag`, `TaskTag`, `ChecklistItem` and `LogCutoff` seed it with Things' defaults, and `thingstest.Days(n)` packs a date relative to today, since views read the clock. Open it with `things.OpenDBAt(f.Path)`. `internal/things/db_test.go` shows the pattern.
- `internal/output` compares printers with golden files in `testdata/`; refresh them with `go test ./internal/output -update` and read the diff.
- `internal/cmd/cmd_test.go` runs whole commands against a fixture, with stub `open`, `osascript`, `security` and `pgrep` on PATH that only log their arguments; assert on `h.calls()`. Commands print through `stdout`/`stderr` (the cobra command's writers), never `os.Stdout` or `fmt.Print`.

Integration tests (`-tags=integration`) compare DB query results against JXA output to verify SQLite queries match what the Things GUI shows. They require Things 3 to be running.

## Releasing

Pushing a `v*` tag runs `.github/workflows/release.yml`, which renders `packaging/homebrew/things-cli.rb` (its `@VERSION@` and `@SHA256@`) into `danott/homebrew-tap`. The formula builds from source, so CGO stays local to each Mac; change it here, never in the tap. `main.go`'s `version` comes from `-X main.version=…`.
