---
when: 
deadline: 
tags: 
list: things-cli
heading: GUI parity
---

# Show This Evening, Someday, reminders and repeats as Things does

Read `start`, `reminderTime` and repeat state from TMTask and print `when:` in Things' own words: today, evening, anytime, someday or a date, with `@HH:MM` for a reminder, plus a `repeats:` line. Agents see where a todo sits in the GUI, and an unedited write-back still changes nothing.

Priority 24 of 33 · Effort: M

## Why

In Things a todo's When is Today, This Evening, Anytime, Someday or a date, with an optional reminder. The todo document reduces all of that to a date or a blank. An agent can't tell Anytime from Someday or the Inbox. It can't see a reminder, and it can't tell it's looking at a repeating todo. That last one matters because the URL scheme docs say `when` "cannot be updated on repeating to-dos". The MCP instructions already promise words that reads never produce.

## Today

- `todosSelect` (internal/things/db.go:144-158) reads `startBucket` but not `t.start` or `t.reminderTime`. Nothing in internal/ mentions `reminderTime`.
- `TodoToMarkdown` builds `when` from `ActivationDate` only (internal/things/markdown.go:22-25). get_todo uses it (internal/mcpserver/server.go:325), and MCP `summarize` does the same thing (server.go:190-192).
- `./things todo show <id>` prints a blank `when:` for an Anytime todo, an Inbox todo and a repeat template. Today's evening todo prints `when: 2026-11-22`. A template prints `deadline: 4001-01-01`, a sentinel that 4 open templates carry.
- Only `todo show --md` prints `start-bucket: evening` (internal/output/output.go:127-131). CLI JSON has `activationDate` and `startBucket` but no start or reminder field (internal/things/types.go:25,34).
- server.go:61 offers `evening`, `anytime` and `someday` for `when:`.
- Writes already take reminders: `todo add x --when today@18:00 --dry-run` gives `when=today%4018%3A00`. The `--when` help (internal/cmd/todo_add.go:59) and README.md:160 don't mention `@HH:MM`.
- In the local DB, all 20 open undated `start = 2` rows are repeat templates, so the Someday view is empty. A plain "start 2 means someday" rule would mislabel them. The only reminder values present are 09:00 and 20:00.

## Change

### Read
Select `t.start` and `t.reminderTime`, and mark repeat templates (`rt1_recurrenceRule IS NOT NULL`) and instances (`rt1_repeatingTemplate IS NOT NULL`). Add these fields to `Todo`:
- `Start`: `inbox`, `anytime` or `someday`
- `Reminder`: `"HH:MM"`
- `Repeats`: `template` or `instance`

Decode the reminder with hour `(v>>26)&0x1F` and minute `(v>>20)&0x3F`. These are the same masks things.py uses. Every local sample is on the hour, so build a :30 value in a test. Read a template's 4001-01-01 deadline as no deadline.

### When words
Add `things.WhenString(t)`:
- Open todo dated today or earlier: `evening` if `startBucket` is 1, otherwise `today`
- Future date: `YYYY-MM-DD`
- No date: `anytime` for start 1 and `someday` for start 2. Inbox todos and templates get a blank.
- Completed or canceled todo: its date, if it has one
- If there's a reminder, add `@HH:MM`

Use it in `TodoToMarkdown` and MCP `summarize`. When `Repeats` is set, add a read-only `repeats:` line. The parser ignores that line.

### Quiet round trips
In `OmitUnchangedTodoFields` (markdown.go:105-108), drop `when` when it equals `WhenString(current)`. Then an unedited `evening`, `anytime` or `@20:00` is never sent back to Things, so nothing gets rescheduled.

### Docs
Update the `--when` help for add, update and duplicate, README.md:160 and server.go:61. Each should:
- show the `@HH:MM` reminder syntax
- say that a blank `when` means Inbox when reading and "leave as is" when writing
- say that Things won't change `when` on a repeating todo

Dating templates in Upcoming belongs to “Date repeating todos and add Tomorrow, Deadlines and Repeating views”. If “Make todo show --md the same round-trip document get_todo returns” lands first, there's only one document to change, and its `start-bucket:` line gives way to `when: evening`.

## Coordination

- “Make todo show --md the same round-trip document get_todo returns”, “Make the Markdown round-trip lossless for checklists and notes”, “Make document write-back send only what changed, including clears”, this item and “Add --file and stdin Markdown input to todo add and todo update” all edit markdown.go's parser and OmitUnchangedTodoFields, so do them in that order. They also need one meaning for a blank `when:`. The MCP instructions say "blank: no start date" (server.go:61), “Make document write-back send only what changed, including clears” makes a blank clear the date, and this item prints anytime and someday explicitly. Settle it once, in this item's vocabulary table.

## Files

- `internal/things/db.go`
- `internal/things/types.go`
- `internal/things/markdown.go`
- `internal/things/markdown_test.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `internal/cmd/todo_add.go`
- `internal/cmd/todo_update.go`
- `internal/cmd/todo_duplicate.go`
- `README.md`

- [ ] `things todo show <id>` prints `when: anytime` for an Anytime todo and a blank `when:` for an Inbox todo
- [ ] An open This Evening todo prints `when: evening`, and a future todo with a reminder prints `when: YYYY-MM-DD@HH:MM`
- [ ] A repeat template prints `repeats: template`, never `when: someday`, and no `deadline: 4001-01-01`
- [ ] MCP list_todos summaries use the same when words, and CLI `--json` includes start, reminder and repeats
- [ ] Unit tests beside TestUnchangedRoundTripDoesNotMove show that unedited evening, anytime, someday and reminder documents send no `when`
- [ ] A unit test decodes a :30 reminderTime value to "HH:30"
- [ ] README, the --when help and the MCP instructions document `@HH:MM` and the repeating-todo limit
- [ ] go test ./... passes
