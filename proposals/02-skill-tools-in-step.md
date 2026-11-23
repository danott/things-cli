---
when: 
deadline: 
tags: 
list: things-cli
heading: Agents & MCP
---

# Keep the skill, README and MCP instructions in step with the server

Add a unit test that fails when SKILL.md, the README's MCP table or the server's instructions drift from the tools, arguments and frontmatter the server has. Fix the drift it finds today, and reorder the skill's tag swaps so a failed add_tag can't drop a to-do out of the queue.

Priority 2 of 33 · Effort: S

## Why

CLAUDE.md says to keep the skill's tool names in step with the server, but nothing checks it. Several proposals add or change MCP tools (list_logbook, “Let todo complete take the how-it-went note and a completion date”, “Add single-purpose MCP edits: schedule, move, cancel, change tags”, “Add things find, grouped like the GUI's Quick Find”), and each can leave the README table, the instructions or the skill behind. Agents read these texts to decide what to call.

The skill also removes Ready before it adds Working. add_tag only adds tags that already exist, and nothing tells the user to create them. Without a Working tag, the first pass strips Ready, add_tag fails, and the fallback (hand it back as a Question) needs add_tag too. The to-do is left with no workflow tag and silently leaves the queue. A pass interrupted between the two calls does the same.

## Today

- `internal/mcpserver/server_test.go:190-205` checks the nine names against a hardcoded string. No test reads SKILL.md, README.md or the instructions.
- `README.md:378-386` is a hand-written table of signatures like `append_note(id, text)`. They match the input schemas today.
- `internal/mcpserver/server.go:58-65`: the sample document lists id, status, when, deadline, tags, list. `internal/things/markdown.go:30` also writes `heading:`, and write_todo reads it (`markdown.go:217`). That came in on a branch (33b75a0) merged after the MCP server (0ac60c4), and the sample wasn't updated.
- `skills/work-things-project/SKILL.md:35-36` claims with `remove_tag(id, "Ready")`, then `add_tag(id, "Working")`. `:48-52` hands back the same way: remove Working, then add. `:65-66` sends a failed pass back as a Question.
- `server.go:485-495`: add_tag waits, then fails with "it adds only tags that already exist". Neither SKILL.md nor `README.md:406-414` says to create the four tags. This machine has all four; the fresh-setup failure is read from the code, not run.

## Change

### Test
New `internal/mcpserver/docs_test.go` (same package), with `connect(t, newFake())` and `ListTools`:
- README: the table rows under `## MCP server`. Each backticked cell is `name` or `name(args)`; unescape `\|`, split args on `,` and `|`, strip `?`. Fail if a name isn't registered, a tool has no row, or the args differ from the tool's input schema properties.
- SKILL.md: each backticked token that starts with a snake_case word must be a registered tool.
- Instructions: take the frontmatter keys `things.TodoToMarkdown` writes for a sample todo; each must appear as `    key:` in `instructions`.

Read `../../README.md` and `../../skills/work-things-project/SKILL.md` from the package directory.

### Fix today's drift
Add `heading: <heading within list>` to the sample in `instructions`.

### Skill tag order
- Claim: `add_tag(id, "Working")`, then `remove_tag(id, "Ready")`. Pick skips a to-do that already has Working.
- Hand back: add Review or Question, then `remove_tag(id, "Working")`.
- In SKILL.md and the README skill section, say the four tags must exist (`things tag add Ready`, and so on). If add_tag reports a missing tag, stop and tell the user.

## Files

- `internal/mcpserver/docs_test.go`
- `internal/mcpserver/server.go`
- `skills/work-things-project/SKILL.md`
- `README.md`
- `CLAUDE.md`

- [ ] `go test ./internal/mcpserver/` fails when a README MCP row names a tool or argument the server lacks, or a registered tool or argument has no row
- [ ] The same test fails when SKILL.md names a tool the server doesn't register
- [ ] The test fails when TodoToMarkdown writes a frontmatter key the instructions sample lacks, and the sample now has `heading:`
- [ ] SKILL.md claims with add_tag(Working) before remove_tag(Ready), hands back by adding Review or Question before removing Working, and Pick skips to-dos already tagged Working
- [ ] SKILL.md and the README skill section say the four tags must exist and show `things tag add` to create them
- [ ] CLAUDE.md says docs_test.go checks the skill and README against the server
- [ ] go test ./... passes
