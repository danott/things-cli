---
when: 
deadline: 
tags: 
list: things-cli
heading: Logbook
---

# Let todo add and write_todo create todos that are already done

Let `todo add` and write_todo create a todo that is already completed or canceled, with an optional completion date. Work that was never captured can then be logged after the fact and show up in the right logbook horizon.

Priority 11 of 33 · Effort: M

## Why

Notes on how things went live inside the todos and get reviewed with logbook dumps. Work done without a todo is missing from those dumps. The MCP instructions show `status:` and `- [x]` as part of the format, but a create ignores both.

## Today

- `todo add` has no status or date flags (internal/cmd/todo_add.go:57-68). `things todo add X --completed --dry-run` prints `unknown flag: --completed`.
- `AddTodoOptions` has no status (internal/things/urlscheme.go:105-117).
- `parseFrontmatterIntoAdd` skips `status` (internal/things/markdown.go:164-187), and `ParseTodoMarkdown` flattens the checklist to titles (markdown.go:133, 245-252). MCP `createTodo` uses the same path (internal/mcpserver/server.go:418-428).
- `todo add --edit --dry-run` with `status: completed`, `- [x] already done` and `- [ ] still open` prints an open todo with plain items:

```
things:///add?checklist-items=already%20done%0Astill%20open&list=Inbox&notes=...&title=...
```

The URL scheme docs say `add` takes `completed`, `canceled` and `completion-date` (ignored when not done or in the future), and a JSON create takes the same plus `completed` on checklist items, with no auth token. The logbook filters on status and `stopDate` (internal/things/db.go:495) and groups `--md` by stop day (internal/output/logbook_markdown.go:58). Tested on throwaway todos on 2026-11-23: an add URL with `completed=true` or `canceled=true` and a zoned `completion-date` (`2026-11-19T15:00:00Z`, `2026-11-19T16:00:00Z`) creates a logged todo with that `stopDate`, and needs no auth token. With a date alone, a time without a zone or a future time, the add still creates the logged todo but dates it at the time of the write. A `things:///json` create honours `completed`, `canceled` and a zoned `completion-date` on the todo, and `completed` or `canceled` on each checklist item (dated at the time of the write). A future `completion-date` logs the todo now. A `completion-date` without a zone makes Things drop the whole payload, every item in it, and nothing reports an error, so the JSON path has to send the offset too.

## Change

### Flags
- Add `Status *Status` and `CompletionDate string` to `AddTodoOptions`; `AddTodo` calls `b.SetStatus` (urlscheme.go:40) and sets `completion-date`.
- Add `--completed`, `--canceled` and `--completed-at` to `todo add`. `--completed-at` takes `YYYY-MM-DD`, `YYYY-MM-DDTHH:MM`, RFC3339 or `yesterday`, in local time. A date alone means 12:00 that day, or now if 12:00 today hasn't come yet. Refuse anything later than now. Always send the date as RFC3339 with its offset, because Things ignores one without a zone. Refuse both statuses together, a date with neither, and a date later than now. Things wouldn't report any of them: the add URL ignores a future date, and a JSON create logs the todo at the time of the write, so it would land in today's logbook instead of the day asked for.

```bash
things todo add "Paired on release" --completed --completed-at 2026-11-20 --notes "Went well because..."
```

### Documents (`todo add --edit`, write_todo without an id)
- Read `status` and `completion-date` in `parseFrontmatterIntoAdd`, parsing the date with the same parser as the flag and refusing the same cases, and have `ParseTodoMarkdown` return the parsed checklist items. `BuildTodoCreateJSON` always sends the date as RFC3339 with its offset: one without a zone makes Things drop the whole JSON payload without an error.
- When the status isn't open or an item is ticked, send a create through `things:///json`, built by a new `BuildTodoCreateJSON` beside `BuildTodoUpdateJSON`. Otherwise keep the add URL.
- Add `status: open` to `BlankTodoMarkdown`.
- In `createTodo`, note when the new todo's status differs from the document's. Say in the MCP instructions that a create honours `status`, `completion-date` and `- [x]`.
- Teach the test fake to drop a whole `/json` payload whose `completion-date` has no zone, and a JSON create: its `/json` case assumes an update (internal/mcpserver/server_test.go:82).

### Out of scope
- `creation-date`: the logbook doesn't use it, and a backdated one hides the todo from `NewestTodoTitled` (db.go:776 `creationDate >= ?`), so write_todo would time out.
- Ticking existing todos (“Let todo complete take the how-it-went note and a completion date”), `- [-]` items (“Make the Markdown round-trip lossless for checklists and notes”), `project add`.

## Coordination

- “Let todo complete take the how-it-went note and a completion date” and this item both add a completion date. Share one parser and one name: `--completed-at` on the CLI and `completed_at` over MCP, with the same accepted formats and a refusal of future dates. Whichever lands first owns it. “Let todo complete take the how-it-went note and a completion date” also covers `project complete/cancel`.
- “Confirm CLI and MCP todo writes in the DB and name what didn't apply” (L) comes after the headline write items: “Let todo complete take the how-it-went note and a completion date”, this item and “Add things todo note, appending a paragraph as MCP append_note does”. Until it lands, those should wait through the MCP server's existing update and waitFor, which “Confirm CLI and MCP todo writes in the DB and name what didn't apply” then moves into its shared helper, rather than each adding a CLI wait loop of its own.

## Files

- `internal/things/urlscheme.go`
- `internal/things/markdown.go`
- `internal/things/markdown_test.go`
- `internal/cmd/todo_add.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `README.md`

- [ ] `things todo add X --completed --completed-at 2026-11-20 --dry-run` prints an add URL with `completed=true` and a 2026-11-20 completion date carrying the local offset
- [ ] `--completed-at` without `--completed` or `--canceled`, a future date, or both statuses together exits non-zero with a message
- [ ] `todo add --edit --dry-run` on a document with `status: completed` and a `- [x]` item prints a `things:///json` create with `completed` on the todo and on that item
- [ ] An MCP test creates a todo through write_todo with `status: completed` and a ticked item, and the answer shows it completed with the item still ticked
- [ ] A document with an open status and no ticked items still creates through the add URL
- [ ] README (todo add flags, frontmatter fields) and the MCP instructions describe status and completion-date on create
- [ ] go test ./... passes
