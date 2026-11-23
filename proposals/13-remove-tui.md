---
when: 
deadline: 
tags: 
list: things-cli
heading: Focus
---

# Remove the TUI and its custom-action config, keeping Log Completed

Delete the Bubbletea TUI, its custom-action config and every -i/--interactive flag. Keep the TUI's one GUI-only action as `things log-completed`, using Things' own `log completed now` command.

Priority 13 of 33 · Effort: S

## Why

The audit brief said the TUI may no longer be necessary. The CLI is for agents, and the TUI is a second, human-only interface on top of it.

- It is 1,084 of 5,811 non-test Go lines and the only user of bubbletea, bubbles, lipgloss, BurntSushi/toml and fsnotify.
- It holds a third copy of the Markdown edit pipeline and a second This Evening header, so removing it first makes “Make document write-back send only what changed, including clears” and “Print the This Evening header only in the Today view” smaller.
- `~/.config/things-cli/` does not exist, so no custom actions are configured.
- Log Completed (Items menu in the GUI) is reachable only from the TUI's X key, and it clicks the menu through System Events. That needs Accessibility permission and names the menu by its English titles. Things' dictionary has a direct command.

## Today

- `interactive.go` 962 lines, `config.go` 122. Importers: `view.go:32-46,114`, `todo_list.go:60-85,112`, `todo_show.go:47-62,82`.
- Edit pipeline copies: `interactive.go:728-750`, `todo_update.go:41-47`, `mcpserver/server.go:362-371`.
- `jxa.go:264-271` LogCompleted clicks `menu item "Log Completed" of menu "Items"`; its only callers are `interactive.go:360,525`.
- `sdef /Applications/Things3.app` lists `log completed now` (THGSlogc, "Log completed items now").
- `editor.TempFile` (`editor.go:50-64`) is only called from `interactive.go:561`.
- The `*WithCompleted` DB functions stay: MCP `list_todos` uses them (`server.go:27-33,286-295`).
- Docs: `README.md:66-68,127-129`, Custom actions `337-372`; `CLAUDE.md:39` still says `internal/tui/`.

I stripped the TUI in a scratch copy and ran `go mod tidy`: binary 17,641,154 to 16,322,098 bytes, `go list -deps .` 281 to 252, direct requires 8 to 3. `go vet ./...` (also with `-tags=integration`) and `go test ./...` passed.

## Change

1. Delete `internal/interactive/` and `internal/config/`.
2. In `view.go`, `todo_list.go` and `todo_show.go`, remove the two imports, `flagInteractive`, the `if flagInteractive {…}` block and the `-i` registration. In `todo_list.go` also drop `title` and `addList`; only the TUI read them, and they won't compile unused.
3. Delete `editor.TempFile`. Run `go mod tidy`. gofmt only the touched files.
4. Make `things.LogCompleted` run this, and fix its doc comment (drop the leavesTombstone claim, which I couldn't confirm; say it advances the `manualLogDate` cutoff `db.go:303-306` reads):

```applescript
tell application "Things3" to log completed now
```

5. Add `things log-completed` in the Commands group. `--dry-run` prints that exact script.
6. README: delete 66-68, 127-129 and the Custom actions section; document `log-completed` next to the logbook. CLAUDE.md: delete line 39 and add "log completed" to the JXA list on line 25.
7. List each TUI key's replacement in the commit message:

- x, ctrl+x: `todo complete`, `todo cancel`, `todo incomplete`
- X: `things log-completed`
- enter, e, o: `todo show`, `todo update --edit`, `todo show --gui`
- a: `todo add --when today --list <project>`
- c, C: `todo show --md | pbcopy`
- custom actions: `todo show --json | your-script`
- completed-but-unlogged items in views: MCP `list_todos` with `include_completed`

## Coordination

- This item and “Make every flag and argument work or fail, and emit [] for empty JSON” both remove the -i/--interactive flags (view.go:114, todo_list.go:112, todo_show.go:82). Do this item first so “Make every flag and argument work or fail, and emit [] for empty JSON” audits a smaller surface. No ~/.config/things-cli/config.toml exists, so removing custom actions breaks nothing on this machine.
- “Fix docs drift, report the build version, and drop stale files” and this item both edit CLAUDE.md's package layout. I moved hygiene early because every queued agent reads CLAUDE.md, and its internal/tui line is wrong. This item then deletes the line. `gofmt -l .` lists only internal/things/testhelpers_test.go. Hygiene can gofmt that file and drop CLAUDE.md's "Some files aren't gofmt-clean" caveat, after “Delete dead helpers and move JXA readers into integration tests” if that item moves the JXA readers into the same test files.

## Files

- `internal/interactive/interactive.go`
- `internal/config/config.go`
- `internal/cmd/view.go`
- `internal/cmd/todo_list.go`
- `internal/cmd/todo_show.go`
- `internal/cmd/root.go`
- `internal/cmd/log_completed.go`
- `internal/things/jxa.go`
- `internal/editor/editor.go`
- `go.mod`
- `go.sum`
- `README.md`
- `CLAUDE.md`

- [ ] `things today -i` fails with an unknown-flag error, and internal/interactive and internal/config no longer exist
- [ ] go.mod's direct requires are only go-sqlite3, modelcontextprotocol/go-sdk and cobra; `go list -deps . | grep -c charmbracelet` prints 0
- [ ] `things log-completed --dry-run` prints `tell application "Things3" to log completed now` and changes nothing
- [ ] `grep -rn "System Events" internal` finds nothing
- [ ] README and CLAUDE.md updated: no -i/--interactive, no Custom actions section, no internal/tui line, log-completed documented
- [ ] go vet ./... and go test ./... pass
