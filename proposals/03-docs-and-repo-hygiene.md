---
when: 
deadline: 
tags: 
list: things-cli
heading: Polish
---

# Fix docs drift, report the build version, and drop stale files

Bring CLAUDE.md, the README and three comments in line with the code, make `things version` report the build, and remove docs/archive and the leftover .claude/settings.json.

Priority 3 of 33 · Effort: S

## Why

- The work-things-project loop starts from CLAUDE.md, which names a missing package and the wrong write fallback.
- The goal is a focused tool; archived plans that call the database "OFF LIMITS" and pitch a TUI pull the other way.
- `things version` and MCP serverInfo say "dev", so a stale binary looks like a fresh one. The repo-root binary is two commits behind HEAD.
- .claude/settings.json came in with the companion-folder scripts (e621f1e) that 72ef43c untracked. It pre-approves Slack, Notion, Asana, Gmail and Calendar reads for every session here, the to-do loop included.

## Today

- CLAUDE.md:39 names `internal/tui/`; the TUI is internal/interactive + internal/config. internal/editor is missing.
- CLAUDE.md:18 warns "Some files aren't gofmt-clean"; `gofmt -l .` lists only internal/things/testhelpers_test.go.
- CLAUDE.md:25 and README.md:424 say JXA covers what the URL scheme can't, including complete/cancel. Fallback writes are AppleScript via `osascript -e` (jxa.go:44-60, 173-264); JXA readers have no non-test callers; the URL scheme completes fine (urlscheme.go:38-50, server.go:544).
- CLAUDE.md:36: output is "plain text vs JSON"; it also writes Markdown.
- README.md:8 `go install` names the binary `things-cli` (ran it into a scratch GOBIN). README.md:21 omits `todo incomplete`, `json` updates and `mcp` as token users; README.md:211-217 omits `todo incomplete`.
- markdown.go:41-43 says checklist completion resets on write-back; markdown.go:322-325 sends it per item. db.go:240 says `DBListTodos`; db.go:363 says "(interactive)".
- main.go:5 `var version = "dev"`; `./things --version` → `unknown flag`; yet Go already stamps the build: `go version -m ./things` → `v0.0.0-20261122194507-0d8f950ce8cd+dirty`.
- docs/archive: 9 files, 1,134 lines. .claude/settings.json: 57 rules, 56 for connectors plus `Bash(update-things:*)`, a command not in the repo.

## Change

### CLAUDE.md
- `gofmt -w internal/things/testhelpers_test.go`; line 18 becomes "Keep `gofmt -l .` empty."
- Lines 14, 25: AppleScript (`osascript -e`, jxa.go) handles area/tag CRUD, delete, and CLI complete/cancel (no token needed). JXA is for integration tests.
- Line 36: text, JSON, Markdown and Logbook Markdown.
- Add internal/editor. Replace `internal/tui/` with internal/interactive and internal/config, or drop it if “Remove the TUI and its custom-action config, keeping Log Completed” has landed.

### README
- Install: lead with `go build -o ~/go/bin/things .`, note CGO needs the Xcode Command Line Tools, drop `go install`.
- Line 3: the database is read-only and undocumented.
- Line 21: add `todo incomplete`, `json` updates, `mcp` writes. Document `todo incomplete` and `things completion zsh`. Line 424: match CLAUDE.md.

### Comments
Delete markdown.go:41-43; fix db.go:240 and db.go:363.

### Version
When version is "dev", use `debug.ReadBuildInfo().Main.Version` unless it is empty or "(devel)". Resolve once in `cmd.Execute`; set root `Version` so `--version` works; pass it to `version` and `mcp`.

### Remove
- `git rm -r docs/archive`. Its live idea, Logbook reflection, is in “Add named horizons to things logbook (last-week, this-month, 30d)” and “Scope the logbook by project, area, tag and status, with area context”.
- .claude/settings.json is permission config, so you decide: `git rm` it, moving wanted grants to ~/.claude. If the agent can't, hand back tagged Question with only this step left.

## Coordination

- This item and “Remove the TUI and its custom-action config, keeping Log Completed” both edit CLAUDE.md's package layout. I moved hygiene early because every queued agent reads CLAUDE.md, and its internal/tui line is wrong. “Remove the TUI and its custom-action config, keeping Log Completed” then deletes the line. `gofmt -l .` lists only internal/things/testhelpers_test.go. Hygiene can gofmt that file and drop CLAUDE.md's "Some files aren't gofmt-clean" caveat, after “Delete dead helpers and move JXA readers into integration tests” if that item moves the JXA readers into the same test files.

## Files

- `CLAUDE.md`
- `README.md`
- `internal/cmd/root.go`
- `internal/cmd/version.go`
- `internal/things/markdown.go`
- `internal/things/db.go`
- `internal/things/testhelpers_test.go`
- `docs/archive/`
- `.claude/settings.json`

- [ ] `gofmt -l .` prints nothing, and CLAUDE.md says to keep it that way
- [ ] Every package CLAUDE.md lists exists under internal/, and CLAUDE.md and README name AppleScript (`osascript -e`) as the write fallback
- [ ] `go build -o things . && ./things --version` prints the Go-stamped module version, and `things version` and MCP serverInfo show the same string
- [ ] The README's install steps produce a binary named `things`, and the README documents `todo incomplete` and `completion`
- [ ] `git ls-files docs` prints nothing
- [ ] `git ls-files .claude` prints nothing, or you chose to keep the file
- [ ] README and CLAUDE.md updated; go test ./... passes
