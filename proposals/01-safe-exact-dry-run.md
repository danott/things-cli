---
when: 
deadline: 
tags: 
list: things-cli
heading: Correctness
---

# Redact the auth token in --dry-run and print the exact AppleScript

Make --dry-run print the real auth token as REDACTED, and make AppleScript-backed commands print the exact script they would run. Agents can then preview writes without putting the token in transcripts, and trust that the preview is what runs.

Priority 1 of 33 · Effort: S

## Why

CLAUDE.md tells agents to "Use `--dry-run` to preview the URL without executing" (CLAUDE.md:83). An agent that follows it copies the Keychain token into its transcript and logs. A preview is only useful if it is the thing that runs; today the AppleScript previews are hand-written look-alikes.

## Today

### The token is printed
`Build()` (internal/things/urlscheme.go:55-61) is used both to open and to print. `auth-token` is set at :123, :170 and :252. Dry-run prints `b.Build()` in todo_update.go:53 and :61, todo_complete.go:23 (incomplete), todo_duplicate.go:29, project_update.go:29 and json.go:66.

```
$ things todo update SOMEID --title New --dry-run   # token from Keychain, masked here
things:///update?auth-token=<22 chars>&id=SOMEID&title=New
$ THINGS_AUTH_TOKEN=TESTTOKEN things json --data '[{"type":"to-do","attributes":{"title":"x"}}]' --dry-run
things:///json?auth-token=TESTTOKEN&data=...
```

json.go:62 ignores the error from `ResolveAuthToken`, so it sends the token on creates (which don't need it) and sends an update with no token when none resolves.

`OpenURL` (urlscheme.go:71-77) puts `open`'s output in its error, and `open` echoes the whole URL on failure (checked with an unknown scheme: `No application knows how to open URL zzz:///update?auth-token=FAKESECRET...`). The MCP server returns that error to the agent (internal/mcpserver/server.go:379, :527, :563).

### AppleScript previews differ from what runs
```
$ things tag add 'x"y' --parent p --dry-run
AppleScript: make new tag {name:"x\"y", parent tag:"p"}
$ things todo complete 'ab"c' --dry-run
AppleScript: set status of to do id "ab"c" to completed
```
The real scripts (internal/things/jxa.go:175, :245) start with `tell application "Things3" to`, use `with properties`, say `parent tag:tag "p"`, and escape the id. The previews are separate Printf calls in tag_add.go:19-23, tag_rename.go, tag_delete.go, area.go:65/80/95, todo_complete.go:40/55/70, project_complete.go:17/32/47.

The escaper itself is sound: run through `osascript -e 'return "..."'`, quotes, backslashes, newlines, emoji and `" & (do shell script "x") & "` all stay one literal. No test pins this, and there are no URL builder tests at all.

## Change

### URL writes
- Add `func (b *URLBuilder) Redacted() string`: `Build()` with the `auth-token` value replaced by `REDACTED`. Every `if flagDryRun` print uses it. `Open()` keeps `Build()`.
- In `json`, send `auth-token` only when a top-level item has `"operation": "update"`. If one does and no token resolves, return the auth error instead of opening the URL.
- In `OpenURL`/`OpenURLForeground`, replace the token value in `open`'s output before returning the error.

### AppleScript writes
Make each helper in jxa.go return the script, and run it separately, like the URL builder:

```go
type AppleScript string
func (s AppleScript) Run() error { _, err := RunAppleScript(string(s)); return err }
func CompleteTodo(id string) AppleScript { ... }
```

Commands do `s := things.CompleteTodo(id); if flagDryRun { fmt.Println(s); return nil }; return s.Run()`. Dry-run prints the script with no prefix, so the printed text is exactly what goes to `osascript`. Delete the hand-written Printf previews.

### Tests
Add internal/things/urlscheme_test.go and a script test: the token never appears in `Redacted()`; each AppleScript builder's output for tricky names matches the expected literal.

## Coordination

- This item should land before “Let todo complete take the how-it-went note and a completion date”. That item keeps CLI complete and cancel on AppleScript and has `--dry-run` print the JXA script that sets the note, status and completion date. It should build that preview with this item's exact-script builders, not add another hand-written one.

## Files

- `internal/things/urlscheme.go`
- `internal/things/jxa.go`
- `internal/things/urlscheme_test.go`
- `internal/things/jxa_test.go`
- `internal/cmd/json.go`
- `internal/cmd/todo_update.go`
- `internal/cmd/todo_complete.go`
- `internal/cmd/todo_duplicate.go`
- `internal/cmd/todo_add.go`
- `internal/cmd/todo_show.go`
- `internal/cmd/project_add.go`
- `internal/cmd/project_update.go`
- `internal/cmd/project_show.go`
- `internal/cmd/project_complete.go`
- `internal/cmd/view.go`
- `internal/cmd/tag_add.go`
- `internal/cmd/tag_rename.go`
- `internal/cmd/tag_delete.go`
- `internal/cmd/area.go`
- `README.md`
- `CLAUDE.md`

- [ ] `THINGS_AUTH_TOKEN=TESTTOKEN things todo update X --title New --dry-run` prints `auth-token=REDACTED` and not TESTTOKEN; same for `todo incomplete`, `todo duplicate`, `project update`, `todo update --edit` and `json`
- [ ] `things json --data '[{"type":"to-do","attributes":{"title":"x"}}]' --dry-run` prints no auth-token; an update payload with no resolvable token fails with the auth error
- [ ] `things tag add 'x"y' --parent p --dry-run` prints `tell application "Things3" to make new tag with properties {name:"x\"y", parent tag:tag "p"}`, the string CreateTag runs
- [ ] No command keeps a hand-written AppleScript preview; each AppleScript command prints the value it passes to osascript
- [ ] A failed `open` returns an error without the token value
- [ ] Unit tests pin escaping of `"`, `\`, newline, emoji and `" & (do shell script "x") & "`
- [ ] README --dry-run row and CLAUDE.md dry-run tip say the token shows as REDACTED
- [ ] go test ./... passes
