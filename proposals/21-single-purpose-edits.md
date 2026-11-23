---
when: 
deadline: 
tags: 
list: things-cli
heading: Agents & MCP
---

# Add single-purpose MCP edits: schedule, move, cancel, change tags

Give the MCP server small tools to reschedule, move, cancel and retag a todo, plus list_tags, so an agent stops rewriting a whole document for a one-field change. Add `things todo move --to Inbox`, which nothing supports today.

Priority 21 of 33 · Effort: M

## Why

Agents reschedule, refile and retag often. Today everything except tags goes through write_todo, which replaces title, notes, tags and checklist. A stale document can cost the user their notes.

The skill claims a todo in two writes. If the second fails (add_tag only adds tags that already exist), the todo has lost Ready without gaining Working, and it drops out of the queue. A single tags write either lands whole or not at all.

## Today

- `server.go:109-157` has no tool to list tags, schedule, move or cancel. write_todo is DestructiveHint true (`:106`, `:136`).
- remove_tag already replaces all tags in one JSON write (`:511-527`). add_tag uses URL `add-tags` and errors after the wait if the tag is missing (`:490-494`).
- `SKILL.md:35-36` claims a todo with `remove_tag(Ready)` and then `add_tag(Working)`.
- `URLBuilder.Set` drops empty values (`urlscheme.go:24-29`). So `todo update ABC --deadline "" --dry-run` prints a URL without `deadline=`, which is the documented way to clear a deadline.
- The URL `update` command doesn't list `anytime` for `when`, but the JSON to-do does. `list`/`list-id` take only a project or an area. AppleScript has `move … to list` (sdef `THGSmvtl`), and read-only JXA `lists()` includes `TMInboxListSource`.
- `Todo` doesn't read TMTask.start (0 Inbox, 1 Anytime, 2 Someday) or reminderTime (`types.go:18-41`, `db.go:144-159`). So no wait can confirm that a todo is now in Someday, Anytime or the Inbox.

## Change

### MCP tools
Each tool sends one write and waits with a done predicate (`update`/`waitFor`, `server.go:551-595`). Annotate each one idempotent and non-destructive.
- `list_tags()`: id, name and parent, from `DB.ListTags` (`db.go:790`). Add ListTags to `Store`.
- `schedule_todo(id, when?, deadline?)`: `when` is today, evening, tomorrow, anytime, someday or YYYY-MM-DD, plus `@HH:MM` for a reminder, sent as JSON. `deadline: ""` clears the deadline with URL `deadline=`, through a new builder method that keeps empty values. On timeout, say that repeating todos can't be rescheduled.
- `move_todo(id, to, heading?)`: `to` is `Inbox`, or a project or area name or id (URL `list-id`/`heading-id`). For Inbox, run AppleScript `move to do id "…" to list id "TMInboxListSource"`. The move is done when start is 0 and the todo has no project, area or heading.
- `cancel_todo(id)`: URL `canceled=true`, the way complete_todo works.
- `change_tags(id, add[], remove[])`: if any tag in `add` doesn't exist, error and name it before writing. Otherwise send one JSON `tags` replace. Keep add_tag and remove_tag, since 0ac60c4 kept those names.

Read `start` and `reminderTime` into `Todo`, unless “Show This Evening, Someday, reminders and repeats as Things does” has already done it. The test fake clears checklists on every JSON write. Change it to touch checklists only when the write sends them.

Before building the Inbox move, check by hand on a throwaway todo inside a project: the AppleScript move must clear project, area and heading and set start to 0. If it doesn't, drop the Inbox target.

### CLI
`things todo move <id> --to Inbox|<project or area> [--heading H]`, like the GUI's Move. For Inbox, `--dry-run` prints the AppleScript.

### Docs and skill
List the new tools, with the `@HH:MM` form, in the server instructions and the README. Note that the MCP host now needs Automation access to Things. In SKILL.md, claim with `change_tags(add: [Working], remove: [Ready])`. Hand back with append_note plus one change_tags or complete_todo. Start with list_tags, and stop if Ready, Working, Question or Review is missing.

Clearing fields through a write_todo document stays with “Make document write-back send only what changed, including clears”.

## Files

- `internal/mcpserver/server.go`
- `internal/mcpserver/server_test.go`
- `internal/things/urlscheme.go`
- `internal/things/jxa.go`
- `internal/things/db.go`
- `internal/things/types.go`
- `internal/cmd/todo.go`
- `internal/cmd/todo_move.go`
- `skills/work-things-project/SKILL.md`
- `README.md`
- `CLAUDE.md`

- [ ] MCP `list_tags` returns every tag with id, name and parent
- [ ] `schedule_todo` sets today, evening, someday, a date and a date@HH:MM reminder, `deadline: ""` clears the deadline, and each call answers only once the DB shows the change
- [ ] `move_todo(id, "Inbox")` on a todo inside a project leaves it in the Inbox with no project, area or heading (checked by hand in Things)
- [ ] `change_tags(id, add: [Working], remove: [Ready])` sends one write, and errors without writing when a tag in add doesn't exist
- [ ] `cancel_todo` cancels a todo, and none of the new tools is annotated destructive
- [ ] `things todo move <id> --to Inbox --dry-run` prints the AppleScript, and `--to <project>` prints a things:///update URL with list-id
- [ ] SKILL.md claims and hands back with change_tags and preflights with list_tags; README, CLAUDE.md and the server instructions list the new tools
- [ ] go test ./... passes
