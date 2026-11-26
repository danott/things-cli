---
name: things
description: Read and change the user's Things 3 tasks with things-cli, through the `things` MCP tools or the `things` command. Use for any question or change about their to-dos, projects, areas, tags, Today, Inbox, Upcoming, deadlines or Logbook ("what's on today", "add a to-do", "what did I finish last week", "tick off X"), and whenever the user mentions Things.
---

# Things 3

Things 3 is the user's task manager. things-cli reads its database directly
(read-only, fast) and writes through Things' own URL scheme and AppleScript, so
every change shows up in Things like one made by hand.

There are two ways in. Use the `things` MCP tools when they are available; they
take and return the same Markdown documents and wait for each write to land.
Otherwise run the `things` command. Both reach the same data.

## The todo document

A todo is a Markdown document, and `get_todo` and `things todo show` return it:

```markdown
---
id: 4Fa9…
status: open
when: today
deadline: 2026-12-01
tags: Errands, Home
list: Kitchen Remodel
heading: Plumbing
---

# Replace the faucet

Notes, as Markdown.

- [ ] Buy the cartridge
- [x] Measure the old one
- [-] Call the plumber
```

`when:` is `today`, `evening`, `tomorrow`, `anytime`, `someday` or a date, with
`@HH:MM` for a reminder; blank means the Inbox. `- [ ]` is open, `- [x]`
completed, `- [-]` canceled. Lines after `heading:` (`created:`, `modified:`,
ids) are for reading and ignored on write.

To change a todo, get it, edit the document, and write the whole thing back
with `write_todo` (or `things todo update --file`). Only what differs is sent:
a frontmatter line you leave out leaves that field alone, but notes or
checklist lines you delete are removed. Leave out `id:` to create a todo.

For one small change, prefer the tool that changes only that: `append_note`,
`add_tag`, `remove_tag`, `change_tags`, `schedule_todo`, `move_todo`,
`complete_todo`, `cancel_todo`. They can't drop a field by accident.

## Finding things

- A view: `list_todos` with `view` (`inbox`, `today`, `upcoming`, `anytime`,
  `someday`), or `things today`, `things inbox`, `things upcoming`.
- A project or area's to-dos: `list_todos` with `project` or `area`, narrowed
  by `tag`; `get_project` for a project's page with its headings.
- By name: `find`, with `deep` to search notes, checklists and the Logbook too.
- What exists: `list_projects`, `list_areas`, `list_tags`.
- What was done: `list_logbook` with a horizon (`today`, `yesterday`,
  `this-week`, `last-week`, `this-month`, `30d`, `2026-10`), or `since` and
  `until`. It includes each item's notes, which is where how it went lives.

Ids are stable; titles can repeat. Once you have an id, use it.

## Working well

- Ask before changing more than the user asked for. Moving, rescheduling or
  completing several to-dos at once is a change they should see first: list
  what you'll do, then do it.
- A tag, project or area that doesn't exist fails before anything is written.
  Use `list_tags` or `list_projects` to check the name, and don't invent new
  ones; making tags and areas is the user's call (`things tag add`,
  `things area add`).
- When completing work you did, say how it went with `complete_todo`'s `note`,
  and use `completed_at` if it was finished on another day.
- Editing any checklist item re-sends the whole checklist: every item gets a
  new id and ticked ones are re-dated. That's expected.
- Things won't change `when` or the deadline of a repeating to-do.
- The MCP tools never delete. The CLI can (`things todo delete`,
  `things project delete`); only run those when the user asks for exactly that.

## The CLI

Run `things --help` and `things <command> --help` for every flag. The ones
agents use most:

```bash
things today --json                       # also inbox, upcoming, anytime, someday, deadlines
things find kitch --json                  # --deep searches notes and the Logbook
things todo list --project "Kitchen Remodel" --tag Ready --json
things todo show <id>                     # the Markdown document
things todo show <id> > todo.md           # edit todo.md, then write it back:
things todo update <id> --file todo.md --dry-run
things todo update <id> --file todo.md
things todo add --file new.md             # a document without id:
things todo add "Buy milk" --when today --list Home
things todo note <id> "How it went: …"
things todo complete <id> --note "How it went: …" --completed-at yesterday
things project show <id> --md
things logbook last-week --md
```

Every write accepts `--dry-run`, which prints the exact URL or AppleScript
without running it, with the auth token shown as `REDACTED`. Writes wait until
Things shows the change and exit 1 naming any field it didn't apply.

## When something fails

- "auth token" errors: Things > Settings > General > Enable Things URLs must
  be on. `things auth` says where the token comes from and what's wrong.
- Can't open the database: the app running things-cli needs access to Things'
  data, under System Settings › Privacy & Security › Files & Folders.
- `move_todo` to the Inbox uses AppleScript, so the host app needs Automation
  access to Things.
- Things not running: writes start it, so the first one can take a few
  seconds.
