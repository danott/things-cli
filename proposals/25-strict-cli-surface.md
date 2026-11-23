---
when: 
deadline: 
tags: 
list: things-cli
heading: Polish
---

# Make every flag and argument work or fail, and emit [] for empty JSON

Make the CLI refuse what it can't do. Empty lists print `[]`, unknown subcommands and stray arguments fail, each flag exists only on the commands that use it, and conflicting or empty flag sets return an error. Agents learn the tool from exit codes, so a silent no-op gives them a wrong answer.

Priority 25 of 33 · Effort: M

## Why

Agents learn this CLI from `--help`, exit codes and JSON. Today several mistakes exit 0 with output that looks right, so an agent can't tell it asked the wrong question. For the horizon workflow, `things logbook last-week` is the obvious guess, and it quietly returns the latest 50 items. Agents need ids to address todos, but only `--json` puts them on every list.

## Today

- `things someday --json` prints `null`, and `| jq '.[].id'` fails with exit 5. All four list printers encode a nil slice as-is (internal/output/output.go:92-96, 197, 250, 278).
- `things todo bogus`, `area bogus` and `tag bogus` print help and exit 0. The group commands have no RunE (area.go:13-16), and cobra v1.10.2 shows help for a non-runnable command before it checks Args (command.go:955-968). `things auth bogus` prints the auth status.
- Where Args is unset, stray arguments are ignored. That covers the views, the four `list` commands, json, auth and version. `things logbook last-week --json | jq length` gives 50, the same as `things logbook`.
- --json, --md and --dry-run are persistent flags on root (root.go:51-53), and README.md:37-45 says they "work on every command". `things version --json` prints plain text, and `things today --dry-run` prints the list.
- Conflicting flags are settled without a message. --morning beats --evening (view.go:81-84). --all beats --limit (view.go:74-76; `logbook --all --limit 3` returns 189). --json beats --md (view.go:93), and --file beats --data (json.go:34-43).
- `things todo update SOMEID --dry-run` prints `things:///update?...&id=SOMEID` and exits 0, though there is nothing to change.
- `things todo add --show-quick-entry --dry-run` fails with `title required (or use --edit)`. README.md:153 shows that exact command, and the URL scheme docs say every `add` parameter is optional.
- `todo list` has no -v (todo_list.go:104 passes false). Project and tag lists never show ids, and area list always does (output.go:239). `anytime --json` is 10,830 bytes, against 1,902 for `anytime -v`.

## Change

1. Encode a nil slice as `[]` in PrintTodosJSON, PrintProjectsJSON, PrintAreasJSON and PrintTagsJSON.
2. Set `Args: cobra.NoArgs` on every view, including logbook (“Add named horizons to things logbook (last-week, this-month, 30d)” can swap in its own validator), and on todo/project/area/tag list, json, auth, auth set and version.
3. Give todo, project, area and tag one shared RunE. With no args it prints help. With any arg it returns `unknown command "x" for "things area"` plus `cmd.SuggestionsFor` matches.
4. Remove the persistent flags on root. Add `addOutputFlags(cmd)` (--json, --md) to the views, todo list/show, project list/show, area list and tag list. Add `addDryRunFlag(cmd)` to every write and to each command that has --gui. On the views and the show commands, --dry-run without --gui is an error.
5. Use `MarkFlagsMutuallyExclusive` for json/md, morning/evening, all/limit and file/data.
6. `todo update` and `project update` fail with `nothing to update: pass a field flag or --edit` when no field flag is `Changed`. --auth-token and --reveal don't count.
7. `todo add --show-quick-entry` with no title builds `things:///add?show-quick-entry=true`.
8. Add -v/--verbose to todo, project, area and tag list. In text the id goes in a trailing column. In --md todo lists it goes in backticks after the title. `logbook --md -v` is an error. Area list stops showing ids unless -v is set.
9. Write empty-state text to stderr using GUI list names, e.g. `No todos in Today.` (now `No todos in today.` on stdout, view.go:106).
10. Add tests. internal/output checks that a nil slice prints `[]`. A new internal/cmd/root_test.go walks NewRootCmd and checks that every runnable command sets Args and that every group rejects `bogus`. Neither test needs Things or the database.

Left to other proposals: an unknown `--project` name returning an empty list belongs to “Resolve titles and ids one way in every command; refuse ambiguity”, and what --dry-run prints belongs to “Redact the auth token in --dry-run and print the exact AppleScript”.

## Coordination

- “Remove the TUI and its custom-action config, keeping Log Completed” and this item both remove the -i/--interactive flags (view.go:114, todo_list.go:112, todo_show.go:82). Do “Remove the TUI and its custom-action config, keeping Log Completed” first so this item audits a smaller surface. No ~/.config/things-cli/config.toml exists, so removing custom actions breaks nothing on this machine.

## Files

- `internal/output/output.go`
- `internal/output/output_test.go`
- `internal/cmd/root.go`
- `internal/cmd/root_test.go`
- `internal/cmd/view.go`
- `internal/cmd/todo.go`
- `internal/cmd/project.go`
- `internal/cmd/area.go`
- `internal/cmd/tag.go`
- `internal/cmd/auth.go`
- `internal/cmd/version.go`
- `internal/cmd/json.go`
- `internal/cmd/todo_list.go`
- `internal/cmd/project_list.go`
- `internal/cmd/todo_show.go`
- `internal/cmd/project_show.go`
- `internal/cmd/todo_add.go`
- `internal/cmd/todo_update.go`
- `internal/cmd/project_update.go`
- `internal/cmd/todo_complete.go`
- `internal/cmd/todo_duplicate.go`
- `internal/cmd/project_add.go`
- `internal/cmd/project_complete.go`
- `internal/cmd/tag_add.go`
- `internal/cmd/tag_rename.go`
- `internal/cmd/tag_delete.go`
- `README.md`
- `CLAUDE.md`

- [ ] `things someday --json` prints `[]` when Someday is empty, and a unit test covers all four list printers with a nil slice
- [ ] `things area bogus`, `things auth bogus`, `things logbook last-week` and `things project list extra` exit 1 with an unknown-command error
- [ ] `things version --json` and `things today --dry-run` exit 1, and `things --help` no longer lists --json, --md or --dry-run as global flags
- [ ] `today --morning --evening`, `today --json --md`, `logbook --all --limit 5` and `json --file a --data b` each exit 1 and name both flags
- [ ] `things todo update <id> --dry-run` with no field flags exits 1 with `nothing to update`, and `things todo add --show-quick-entry --dry-run` prints `things:///add?show-quick-entry=true`
- [ ] `-v` shows ids on todo list, project list, area list and tag list, and `things area list` without -v shows names only
- [ ] internal/cmd/root_test.go fails when a runnable command has nil Args or a group command accepts `bogus`
- [ ] README and CLAUDE.md updated; go test ./... passes
