---
when: 
deadline: 
tags: 
list: things-cli
heading: Correctness
---

# Make tag delete and area delete show what they'd remove, and need --yes

`things tag delete` and `things area delete` delete as soon as they run, and neither a tag nor an area can be restored. The change: say what the delete would touch, refuse unless `--yes` is passed, and delete by id once the name is known to match exactly one tag or area. It also makes `things todo delete` work on completed and canceled todos, which the same AppleScript delete can't find.

Priority 22 of 33 · Effort: S

## Why

The tags Ready, Working, Question and Review drive the work-things-project loop (skills/work-things-project/SKILL.md:25-28). Deleting one takes it off every todo, and the tag can't come back. The MCP server never deletes, by design (internal/mcpserver/server.go:6), but an agent working through Bash can delete a tag in one call.

Deleting an area moves everything in it to the Trash, including finished work. In this database the two areas hold 51 and 41 completed or canceled todos, out of 189 in the logbook. If one of those areas were deleted, that work would drop out of every `things logbook` horizon, and that history is where the notes on how things went live.

## Today

- `internal/cmd/tag_delete.go:15-20` and `internal/cmd/area.go:93-98` call `things.DeleteTag(name)` / `things.DeleteArea(name)` straight away. They don't look the name up, count anything or ask.
- `internal/things/jxa.go:194-198` and `:216-220` run `tell application "Things3" to delete tag "<name>"` (or `delete area`) through osascript.
- `--dry-run` doesn't check that the name exists:

```
$ ./things tag delete "NoSuchTag" --dry-run
AppleScript: delete tag "NoSuchTag"
exit=0
```

- `PRAGMA table_info` shows no `trashed` column on TMTag or TMArea. Cultured Code's AppleScript article says: "An area is not moved to the Trash, but its children will be."
- `GetArea` (`internal/things/db.go:725-733`) matches on uuid or title with `LIMIT 1`, so with two areas of the same name it quietly picks one.
- Todos under a heading have `project` NULL (2 of 2 here), so counting through `TMTask.project` alone misses them.

## Change

### Look up first
Find exact matches by uuid or title: TMTag for tags, TMArea for areas. Fail before any AppleScript runs when nothing matches (`no tag named "X"`) or when more than one area matches (`2 areas are named "X"; pass the id`). If “Resolve titles and ids one way in every command; refuse ambiguity” has landed, use its resolver instead of writing new lookups.

### Count what it touches
- Tag: open todos, logged todos, projects and areas carrying it (TMTaskTag, TMAreaTag), plus child tags (`TMTag.parent`).
- Area: its projects, plus open and logged todos that sit in the area, in its projects, or under those projects' headings. Leave out items already trashed.

### Guard
Without `--yes`, print a summary and exit 1, so an agent's first try fails safely:

```
$ things area delete "Wellness"
Deleting area "Wellness" moves 3 projects and 48 todos (41 completed or canceled) to the Trash.
The area itself can't be restored. Run again with --yes to delete.
```

With `--dry-run`, print the same summary plus the script and exit 0. Making the dry-run script exact is “Redact the auth token in --dry-run and print the exact AppleScript”'s job. With `--yes`, delete by id: `delete tag id "<uuid>"` or `delete area id "<uuid>"`. In the sdef, `tag` has an `id` property, and `area` inherits `id` from `list`. Both id forms worked on a throwaway tag and an empty throwaway area on 2026-11-23.

### Tests
Make the guard a pure function of (counts, yes, dryRun). Pass the AppleScript runner in through a package variable so unit tests never call osascript. Once “Test the SQL views and CLI commands without Things running” provides a fixture database, add tests for the count queries. “Make Trash match the GUI: projects, no cap, openable items, empty”'s `trash --empty` should reuse the same `--yes` guard.

### todo delete on completed and canceled todos

This came up while cleaning up throwaway todos on 2026-11-23, and it fits here because it's the same delete path. `things todo delete <id>` fails on a completed or canceled todo, even though `get name of to do id` finds it:

```
AppleScript: 30:70: execution error: Things3 got an error: Can’t get to do id "AEJomErnSwCQmij6ACAsSW". (-1728): exit status 1
```

It works on open todos. `tell application "Things3" to move to do id "<id>" to list "Trash"` worked on all of them. Use the move in `DeleteTodo` (internal/things/jxa.go:258-262), and in the `todo delete --dry-run` preview (internal/cmd/todo_complete.go:70) unless “Redact the auth token in --dry-run and print the exact AppleScript” has replaced it. `project delete` doesn't have the problem: it trashed a completed throwaway project.

## Coordination

- “Make Trash match the GUI: projects, no cap, openable items, empty”'s guarded `trash --empty` and this item should share one `--yes` convention and one way of reporting counts.

## Files

- `internal/cmd/tag_delete.go`
- `internal/cmd/area.go`
- `internal/things/jxa.go`
- `internal/cmd/todo_complete.go`
- `internal/things/db.go`
- `internal/cmd/delete_guard.go`
- `internal/cmd/delete_guard_test.go`
- `README.md`

- [ ] `things tag delete Ready` without --yes prints the counts of todos, projects, areas and child tags that carry the tag, exits 1, and deletes nothing
- [ ] `things area delete <name>` without --yes prints how many projects and open and logged todos would go to the Trash, heading todos included, and exits 1
- [ ] A name that matches no tag or area, or more than one area, fails before any AppleScript runs, including under --dry-run
- [ ] `--dry-run` prints the same summary plus the AppleScript and exits 0
- [ ] `--yes` deletes by id
- [ ] Unit tests cover the guard through a fake runner and never call osascript
- [ ] README Areas and Tags sections show --yes
- [ ] `things todo delete <id>` moves a completed or canceled todo to the Trash
- [ ] go test ./... passes
