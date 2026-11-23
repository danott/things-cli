---
when: 
deadline: 
tags: 
list: things-cli
heading: Correctness
---

# Make document write-back send only what changed, including clears

Writing back a todo document resends status, deadline, notes, tags and checklist even when they haven't changed, and it can't clear a deadline or start date. Send only what differs, let a blank `deadline:` or `when:` clear the value, and let `--deadline ""` and `--notes ""` clear too.

Priority 17 of 33 · Effort: M

## Why

Adding notes to finished todos is the logbook workflow. Each `write_todo` or `todo update --edit` on a completed todo sends its status and its checklist again. Tested on throwaway todos on 2026-11-23:

- Re-sending the status is harmless on an ordinary todo. Re-sending `completed: true` or `canceled: true`, through JSON or the URL, keeps the completion date. The todo stays in its logbook horizon (`internal/things/db.go:486-490`), and switching a completed todo to canceled keeps the date too.
- Re-sending the checklist replaces every item with a new one, under a new id, and dates each ticked item at the time of the write. An unedited write-back still rewrites the checklist.
- The URL docs say status, when and deadline can't be updated on repeating to-dos, so re-sending the status there may fail (unverified; none could be made for the test).

The doc comment on `OmitUnchangedTodoFields` says an unedited document "never changes anything" (`internal/things/markdown.go:95-97`), and the MCP instructions say a blank `when:` means no start date (`internal/mcpserver/server.go:61`). Neither is true today.

## Today

- `OmitUnchangedTodoFields` (`markdown.go:105-122`) drops only when, list and heading. Status is always parsed (:196-206) and sent as `completed`/`canceled` (:303-313).
- Notes, tags and checklist are always sent (:271-281). Notes are trimmed (:362), and 24 todos have notes that end in whitespace.
- `when` and `deadline` are `omitempty` (:272-273), so a blank value is dropped.
- `matches` (`server.go:395-415`) ignores deadline and when, and `waitFor` checks before it sleeps (:581-586). A write_todo that changes only the deadline answers at once with the old document.
- `URLBuilder.Set` skips empty values (`urlscheme.go:24-29`).

With `EDITOR=true todo update <id> --edit --dry-run`, an unedited completed todo sends `completed: true`, a canceled one sends `canceled: true`, and an open one sends `completed: false` plus its deadline. Blanking `when:` and `deadline:` sends neither field. `todo update XYZ --deadline "" --notes "" --dry-run` prints `things:///update?auth-token=…&id=XYZ` and exits 0.

## Change

### Documents

- Grow `OmitUnchangedTodoFields` into a diff against the current todo. Drop status, deadline, title, notes (compared trimmed), tags (as a set) and checklist (titles and states, in order) when they match. Any checklist edit still sends the whole list and re-dates every ticked item, because the JSON command can't change one item alone. Say so in the MCP instructions. Make those JSON attributes optional.
- When nothing differs, open no URL. The CLI prints "No changes", also with `--dry-run`. `write_todo` returns the current document.
- Record which frontmatter keys appear. A missing key leaves its field alone.
- A blank `deadline:` on a todo that has one opens the documented clear, `things:///update?auth-token=…&id=…&deadline=`, after the JSON command. The JSON docs don't say how to clear a deadline.
- A blank `when:` on a todo with a start date sends `"when": "anytime"`. Someday todos render a blank `when:` (`markdown.go:22-25`), so a blank on a todo without a start date sends nothing.
- `matches` checks deadline and start date when the write sent them.

### Flags

- Add `URLBuilder.Clear(key)`, which writes `key=`. In `todo update` and `project update`, an empty `--deadline` or `--notes` that `cmd.Flags().Changed` reports sends `deadline=` or `notes=`. Rejecting other empty flags belongs to “Make every flag and argument work or fail, and emit [] for empty JSON”.

### Tests

- `markdown_test.go`: unedited open, completed and canceled documents send none of the dropped fields. A blank `deadline:` or `when:` clears the value. A Someday todo's blank `when:` sends nothing.
- `server_test.go`: the fake replaces the checklist only when the key is present and applies `deadline=`. A deadline-only write waits for the change.

The URL docs say status, when and deadline can't be updated on repeating to-dos. Not resending them avoids that. How the JSON command behaves there is unverified.

## Coordination

- “Make todo show --md the same round-trip document get_todo returns”, “Make the Markdown round-trip lossless for checklists and notes”, this item, “Show This Evening, Someday, reminders and repeats as Things does” and “Add --file and stdin Markdown input to todo add and todo update” all edit markdown.go's parser and OmitUnchangedTodoFields, so do them in that order. They also need one meaning for a blank `when:`. The MCP instructions say "blank: no start date" (server.go:61), this item makes a blank clear the date, and “Show This Evening, Someday, reminders and repeats as Things does” prints anytime and someday explicitly. Settle it once, in “Show This Evening, Someday, reminders and repeats as Things does”'s vocabulary table.

## Files

- `internal/things/markdown.go`
- `internal/things/urlscheme.go`
- `internal/things/markdown_test.go`
- `internal/cmd/todo_update.go`
- `internal/cmd/project_update.go`
- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `README.md`

- [ ] An unedited completed, canceled or open document sends no completed, canceled, deadline, notes, tags or checklist-items attribute (markdown_test.go)
- [ ] `EDITOR=true things todo update <id> --edit --dry-run` on an unedited todo prints "No changes" and builds no URL
- [ ] A blank `deadline:` on a todo with a deadline produces `things:///update?…&deadline=`; a blank `when:` on a dated todo sends `"when":"anytime"`; a Someday todo's blank `when:` sends nothing
- [ ] `things todo update X --deadline "" --notes "" --dry-run` prints a URL with `deadline=` and `notes=`, and `project update` does the same
- [ ] A write_todo that changes only the deadline answers with the new deadline (server_test.go)
- [ ] README and the MCP instructions in server.go say how to clear a deadline or start date
- [ ] go test ./... passes
