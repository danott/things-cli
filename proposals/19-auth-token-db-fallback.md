---
when: 
deadline: 
tags: 
list: things-cli
heading: Agents & MCP
---

# Read the auth token from the Things database when none is set

Fall back to the URL-scheme token that Things keeps in its own database, so updates and MCP writes work without `things auth set`. Tidy `things auth` too: show where the token comes from, warn when a stored copy is stale, hide typed input, and add a way to remove the stored copy.

Priority 19 of 33 · Effort: S

## Why

Every update and every MCP write needs the token. On a new Mac, an agent's first write fails with `no auth token found` until a person copies the token out of Settings. Things already stores the token in the database that the CLI reads for everything else, so the copy step gets you nothing. Reading the database needs the same macOS permission the CLI needs anyway, so this gives no new access.

## Today

- `internal/things/auth.go:21-33` resolves the token in this order: flag, `THINGS_AUTH_TOKEN`, Keychain, then an error. It is used by todo update, duplicate and incomplete, project update, `json`, and the MCP server's default `AuthToken` (`internal/mcpserver/server.go:88-90`).
- `TMSettings.uriSchemeAuthenticationToken` has one row, 22 characters long here. I compared hashes only: its SHA-256 matches the Keychain token copied from Settings.
- Things stores its "Enable Things URLs" switch as `uriSchemeEnabled` in `~/Library/Group Containers/JLMPQHK86H.com.culturedcode.ThingsMac/Library/Preferences/JLMPQHK86H.com.culturedcode.ThingsMac.plist`. It is `true` here.
- `AuthStatus` (`auth.go:76-84`) only knows about the env var and the Keychain.
- `things auth set` reads input with `bufio.ReadString` (`internal/cmd/auth.go:37-43`), so the token shows on screen as you type. `KeychainDelete` (`auth.go:67-73`) is only called from `KeychainSet`. There is no `auth delete`.
- `golang.org/x/term` is not in go.mod.

## Change

### Lookup
```go
// internal/things/db.go
// SELECT uriSchemeAuthenticationToken FROM TMSettings LIMIT 1
func (d *DB) AuthToken() (string, error)
```
- `ResolveAuthToken` keeps its signature. The order becomes flag, env, Keychain, Things database. It opens the database with `OpenDB` only when the first three are empty. A NULL value, an empty value or a missing column counts as not found.
- New error: `no auth token found. Turn on Things > Settings > General > Enable Things URLs, or run: things auth set`.
- Split `OpenDB` into path lookup plus an unexported `openDBAt(path)` so tests can open a temp file.

### things auth
- Name the source, for example `Auth token: read from the Things database`. Never print the token.
- If a Keychain token is set and differs from the database token, say so and suggest `things auth delete`. Compare inside the process and never print either value.
- If `uriSchemeEnabled` is false, say that Things URLs are turned off. Read it with `plutil -extract uriSchemeEnabled raw <plist>`.
- `auth set`: when stdin is a terminal, read with `term.ReadPassword` from `golang.org/x/term`, a new direct dependency. Otherwise read one line, so `pbpaste | things auth set` keeps working.
- New `auth delete`: calls `KeychainDelete` and says if nothing was stored.

### Docs
Update the README's "Auth token" section, its line on resolution order, and CLAUDE.md's auth line to show flag > env > Keychain > Things database, and say that most setups need no step at all.

Leave `--dry-run` token redaction to “Redact the auth token in --dry-run and print the exact AppleScript”.

## Files

- `internal/things/auth.go`
- `internal/things/db.go`
- `internal/things/auth_test.go`
- `internal/cmd/auth.go`
- `go.mod`
- `go.sum`
- `README.md`
- `CLAUDE.md`

- [ ] With no flag, no env var and no Keychain entry, `things todo update <id> --title x --dry-run` builds a URL that carries an auth-token instead of failing
- [ ] `things auth` names where the token comes from and never prints the token
- [ ] `things auth` warns when the Keychain token differs from the database token, and when uriSchemeEnabled is false
- [ ] `things auth set` does not show the token on a terminal, and `things auth delete` removes the Keychain entry
- [ ] A unit test covers `(*DB).AuthToken` on a temp SQLite file for a set value, a NULL value and a missing column
- [ ] README and CLAUDE.md updated with the order flag > env > Keychain > Things database
- [ ] go test ./... passes
