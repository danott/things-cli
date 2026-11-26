# things-cli

A command-line interface for [Cultured Code's Things 3](https://culturedcode.com/things/). Writes use documented APIs: the URL scheme, and AppleScript for what it can't do. Reads come from Things' SQLite database, opened read-only; its layout isn't documented by Cultured Code, so a Things update can change it.

## Install

With [Homebrew](https://brew.sh):

```bash
brew install danott/tap/things-cli
```

Homebrew builds it from source on your Mac, with shell completions. `brew upgrade things-cli` takes the newest release, and `--HEAD` builds the latest `main`. To set up every Mac the same way, list it in a [Brewfile](https://docs.brew.sh/Brew-Bundle-and-Brewfile) and run `brew bundle`:

```ruby
tap "danott/tap"
brew "danott/tap/things-cli"
```

Or build from source into a directory on your `PATH`:

```bash
git clone https://github.com/danott/things-cli
cd things-cli
go build -o ~/go/bin/things .
```

The SQLite driver needs CGO, so install the Xcode Command Line Tools first (`xcode-select --install`).

Then connect Claude Code, which installs the [agent skill](#agent-skill) and registers the [MCP server](#mcp-server):

```bash
things setup claude
```

## Auth token

Some commands (`todo update`, `todo duplicate`, `todo incomplete`, `todo note`, `project update`, `json` with updates, and the writes `things mcp` makes) require a Things auth token. Most setups need no step at all: with **Things > Settings > General > Enable Things URLs** turned on, things-cli reads the token from the Things database.

To override it, store one in the macOS Keychain (typing is hidden on a terminal; `pbpaste | things auth set` works too), pass `--auth-token`, or set `THINGS_AUTH_TOKEN`. Priority: `--auth-token` flag > `THINGS_AUTH_TOKEN` env > Keychain > Things database.

```bash
things auth          # where the token comes from (never prints it), and warnings
things auth set      # store one in the Keychain
things auth delete   # remove it, e.g. when `things auth` says it's stale
```

## Common flags

Each flag exists only on the commands where it does something, so a flag a command would ignore is an error. Stray arguments and unknown subcommands are errors too, and conflicting flags (`--json --md`, `--morning --evening`, `--all --limit`) name both.

| Flag | On | Description |
|------|----|-------------|
| `--json` | lists, `show`, and the todo writes that print the result | Output as JSON; an empty list is `[]` |
| `--md` | the same | Output as Markdown |
| `--dry-run` | every write, and views and `show` with `--gui` | Print the exact URL or AppleScript without running it; the auth token shows as `REDACTED` |
| `-v` | views and every `list` | Show ids |

Empty lists print a short note on stderr, so stdout stays empty.

## Views

Each view is a top-level subcommand that lists todos for that view.

```bash
things inbox
things today
things upcoming
things anytime
things someday
things logbook
things trash       # trashed to-dos and projects, newest first, as Things lists them
things trash --gui # open the Trash in Things (AppleScript; the URL scheme has no Trash)
things trash --empty         # says how many items would go, deletes nothing
things trash --empty --yes   # permanently deletes them
things tomorrow     # dated tomorrow, repeating todos included
things deadlines    # open todos and projects with a deadline, by date
things repeating    # repeat templates, with their next date and paused state

# Open in Things.app instead of listing to stdout
things today --gui

# Show todo IDs alongside titles
things today --verbose

# Today morning/evening split
things today --morning
things today --evening

# Narrow a view by tag, or add what was finished since Things last logged
things today --tag Errands
things anytime --include-completed

# Logbook pagination and filtering
things logbook --limit 20
things logbook --offset 40
things logbook --since 2026-01-01
things logbook --until 2026-03-01
things logbook --since 2026-01-01 --until 2026-03-31
things logbook --all

# Named horizons: whole local days, weeks start on your calendar's first day
things logbook last-week --md
things logbook 2026-10 --md
things logbook 30d
things logbook --since last-month --until yesterday

# One slice of the logbook (title or id; they combine with each other and with dates)
things logbook last-week --project "Kitchen Remodel"
things logbook this-month --area Work --md     # includes todos in the area's projects
things logbook --tag Errand --status canceled --all
```

A horizon is one of `today`, `yesterday`, `this-week`, `last-week`, `this-month`, `last-month`, `this-year`, `last-year`, `Nd` (the last N days, today included), `YYYY-MM-DD`, `YYYY-MM` or `YYYY`. `--since` and `--until` take the same words, using the first and last day of each. Text output starts with the range it covers.

`things logbook` alone shows the newest 50 items and says on stderr when there are more. A range (`--since`, `--until`, or both) returns everything finished in it, on or after `--since` and on or before `--until`, in whole local days; add `--limit` to cap it.

### Log completed items

Things moves completed and canceled items to the Logbook on its own schedule. `things log-completed` does it now, like Items > Log Completed, by running `tell application "Things3" to log completed now`. `--dry-run` prints that script without running it.

```bash
things log-completed
```

Every logbook format includes finished projects (`"isProject": true` in JSON) and checklists. Text groups items by day, newest first:

```
Sun 2026-11-22

x Renew passport
x Kitchen Remodel (project)
- Plan the week
```

### Logbook as Markdown

`things logbook --md` writes the logbook in the same Markdown that Logbook, the Apple Reminders companion app, exports, so a Things history and a Reminders history can live side by side and be imported later.

```bash
things logbook --md --all > "Things Logbook.md"
```

```markdown
# Logbook

## 2024-05-02

- [x] Buy tile #Errand #Read-later #kitchen-remodel

- [x] Kitchen Remodel

  The whole thing.

  See <https://example.com/plan>.

## 2024-04-28

- [-] Archive \#team-channel

  - [x] Export history
  - [ ] Tell the team
```

- Each day is a `## YYYY-MM-DD` heading in local time, newest first.
- Completed items are `- [x]`. Canceled ones are `- [-]`.
- Tags follow the title as hashtags, with spaces turned into hyphens. The item's list comes last, as a lowercase, hyphenated hashtag: a todo's project, or its area when it has no project, and a finished project's area. Headings within projects are left out.
- A `#` that starts a word in a title is escaped as `\#`, so it isn't read back as a tag.
- Notes and checklists are indented paragraphs inside their item. Bare `scheme://` links are wrapped in `<…>` so any Markdown app can open them.

## Find

```bash
things find kitch                # names, like Quick Find: lists, areas, projects, tags, then to-dos
things find cafe --deep          # also notes and checklists, plus the Logbook, like Continue Search
things find kitch --json         # every group as an array, every item with its id
things find kitch --gui          # open Things' search window instead
```

Any part of a name matches (`offe` finds "Clean coffee pot"), ignoring case and accents (`cafe` finds `Café`); headings don't. As in Quick Find, to-dos include ones finished but not yet logged and repeating templates; unlike it, `things find` shows every match, not the first three. Checked against Things on iOS.

## Todos

Write commands (`todo add`, `update`, `duplicate`, `complete`, `cancel`, `incomplete`) wait up to 5 seconds (longer while Things starts) until the database shows the change, then print `<id>  <title>`, or the todo with `--json` or `--md`. If Things didn't apply part of it, the command exits 1 and names each field, such as `when (asked 2026-12-01, has none)`. A tag, project or area that doesn't exist fails before anything is written, since Things would drop the tag or file the todo in the Inbox without saying so. `--no-wait` opens the write and returns at once; `--dry-run` never waits.

`todo show` and `project show` also open an id from `things trash`, marked `trashed: true`; titles, writes and MCP only reach live items.

Commands that take a todo or project accept its id or its exact title. A title has to name one item: repeating templates are skipped, an open item wins over a finished one, and one finished since Things last logged wins over one in the Logbook. If more than one is left, or none, the command fails and lists the ids (or suggests a near-miss title) instead of guessing. `--project`, `--area` and `--tag` work the same way.

### List by project, area, or tag

```bash
things todo list --project "Website Redesign"
things todo list --area "Work"
things todo list --tag "Errands"
things todo list --project "Sprint 42" --tag Ready      # a tag narrows a project or area
things todo list --area "Work" --include-completed      # plus todos finished since the last log
```

Give `--project` or `--area`, `--tag`, or a tag with either. Values can be a title or UUID. Every todo keeps all its tags in the output.

### Show

```bash
things todo show <title_or_id>              # print details to stdout
things todo show <title_or_id> --json       # includes checklist items
things todo show <title_or_id> --gui        # open in Things.app
```

### Add

```bash
things todo add "Buy milk"
things todo add "Call doctor" --when today
things todo add "File taxes" --deadline 2026-04-15 --tags "Finance"
things todo add "Draft proposal" --notes "See Q2 brief" --list "Work"
things todo add "Groceries" --checklist-items $'Milk\nBread\nEggs'
things todo add "Review PR" --when today --list "Sprint 42" --heading "In Review"
things todo add "Buy milk" --dry-run        # print URL without opening
things todo add "Task" --reveal             # navigate to the created todo in Things
things todo add --show-quick-entry          # open Quick Entry dialog instead

# Log work that was never captured, on the day it was done
things todo add "Paired on release" --completed --completed-at 2026-11-20 --notes "Went well because..."

# Open $EDITOR to compose the todo as markdown
things todo add --edit
things todo add "File taxes" --edit         # pre-populates the title
```

`--when` accepts `today`, `tomorrow`, `evening`, `anytime`, `someday` or `YYYY-MM-DD`, with `@HH:MM` added for a reminder (`--when today@18:00`). Things won't change `when` on a repeating todo.

`things anytime` and `things someday` follow the sidebar, as Things lists them: loose to-dos first, then each project and area, under an `Area › Project` header in text and `--md`. A Someday project's to-dos stay out of Anytime, and the project itself is a row in Someday (`"isProject": true`). When Things' Settings group Today by project or area, `things today` does too. Project to-dos carry their project's area in `--json`.

`things upcoming` groups by day as Things does: Tomorrow, the next days by weekday, then months and years, with undated repeating todos last. A repeating todo's template carries its next date as `activationDate` and `"repeating": true`; Things' 4001-01-01 "deadline on each repeat" placeholder is left out (see `deadlineOffsetDays`). Things won't change `when` or the deadline of a repeating todo, so `todo update` and `write_todo` refuse to.

In the todo document, `when:` reads in Things' words: `today` or `evening` for an open todo dated today or earlier, the date for a later one, `anytime` or `someday`, and `@HH:MM` for a reminder. Blank means the Inbox (or a repeating template, which also shows `repeats: template`). Writing a document back, an unchanged `when:` sends nothing, and a blank one moves a dated todo to Anytime.

#### Editor format

`--edit` opens `$VISUAL` or `$EDITOR` (fallback: `vi`; arguments such as `code --wait` work) with a markdown document. `--file PATH` (or `--file -` for stdin) reads the same document without an editor, for scripts and agents:

```bash
things todo add --file new.md                       # a document without id:
things todo show <id> > t.md                        # edit t.md, then:
things todo update --file t.md                      # the todo comes from its id:
things todo update <title_or_id> --file - < t.md
```

`--file` and `--edit` can't be combined with field flags such as `--tags`. A document for `todo add` must not carry `id:`. The format:

```markdown
---
when: today
deadline: 2026-04-15
tags: Finance, Work
list: Sprint 42
---

# File taxes

Notes as freeform prose.

- [ ] Gather W-2s
- [x] Fill out forms
- [-] Mail it
```

Frontmatter fields: `status`, `when`, `deadline`, `tags`, `list`, `list-id`, `heading`, `heading-id`, and on a new todo `completion-date`. A new todo with `status: completed` or `canceled`, or with `- [x]` items, is created that way (through a JSON create); `completion-date` takes the same forms as `--completed-at`. The body is free-form: the first `# H1` is the title, `- [ ]` (open), `- [x]` (completed) and `- [-]` (canceled) lines are checklist items, and everything else is notes. A notes line that would read as a checklist item is written with a backslash, `\- [ ] like this`, and the backslash comes off when it's read back. `status:` must be `open`, `completed` or `canceled`.

With `todo update --edit`, only what you changed is sent; saving without edits prints "No changes" and touches nothing. A blank `deadline:` clears the deadline, a blank `when:` moves a dated todo to Anytime, and a frontmatter line you delete leaves that field alone. Editing any checklist item re-sends the whole checklist, which gives every item a new id and re-dates the ticked ones. On the flag path, `--deadline ""` and `--notes ""` clear those fields.

### Update

Requires auth token.

```bash
# Open $EDITOR with the current todo pre-populated
things todo update <title_or_id> --edit

things todo update <title_or_id> --title "New title"
things todo update <title_or_id> --when tomorrow
things todo update <title_or_id> --notes "Replace notes"
things todo update <title_or_id> --append-notes "Follow-up needed"
things todo update <title_or_id> --prepend-notes "Context: "
things todo update <title_or_id> --tags "Urgent,Work"           # replaces all tags
things todo update <title_or_id> --add-tags "Urgent"            # adds without removing existing
things todo update <title_or_id> --deadline 2026-06-01
things todo update <title_or_id> --list "Sprint 43"
things todo update <title_or_id> --list-id <project-id>
things todo update <title_or_id> --heading "In Review"
things todo update <title_or_id> --heading-id <heading-id>
things todo update <title_or_id> --checklist-items $'Step 1\nStep 2\nStep 3'   # replaces all items
things todo update <title_or_id> --append-checklist-items $'Step 4\nStep 5'
things todo update <title_or_id> --prepend-checklist-items "Step 0"
things todo update <title_or_id> --reveal
things todo update <title_or_id> --dry-run
```

### Add a note

Appends a paragraph to the notes, after a blank line, as MCP `append_note` does. Works on finished todos too, keeping their status and completion date, so a how-it-went note lands in the logbook. `--append-notes` on `todo update` and `project update` follows the same rule. Requires an auth token.

```bash
things todo note <title_or_id> "How it went: shipped, import was slow"
git log -1 --format=%B | things todo note <title_or_id> -
```

### Move

```bash
things todo move <title_or_id> --to Inbox                     # AppleScript; the URL scheme can't
things todo move <title_or_id> --to "Sprint 42" --heading "In Review"
```

### Complete, cancel, delete

`--note` (or `--note-file PATH|-`) adds how it went as a paragraph of the notes, and `--completed-at` (`YYYY-MM-DD`, `YYYY-MM-DDTHH:MM`, RFC3339 or `yesterday`; a day alone means 12:00) files it on the day it was really done. With either, one JXA script sets the notes, status and date; `--dry-run` prints it. `project complete` and `project cancel` take the same flags.

```bash
things todo complete <title_or_id>
things todo complete <title_or_id> --note "Went fine" --completed-at yesterday
things todo cancel <title_or_id> --note-file notes.md
things todo delete <title_or_id>
things todo incomplete <title_or_id>   # reopen a completed or canceled todo (needs the auth token)
```

### Duplicate

Requires auth token. Creates a copy; optional flags modify the copy.

```bash
things todo duplicate <title_or_id>
things todo duplicate <title_or_id> --title "Copy of original"
things todo duplicate <title_or_id> --when today --list "Inbox"
things todo duplicate <title_or_id> --dry-run
```

## Projects

### List and show

```bash
things project list
things project list --json
things project show <title_or_id>
things project show <title_or_id> --json
things project show <title_or_id> --gui
```

Add a project with headings and todos from a document in the same format `project show` prints (headings can only be made with a new project):

```bash
things project add --file plan.md
things project incomplete <title_or_id>                  # reopen it
things project duplicate <title_or_id> --title "Q3"      # copy it, headings and todos included
```

`project show` prints the project's page as Things shows it: frontmatter with progress (`27/34`, canceled to-dos counted), the notes, the open to-dos under their headings (empty headings too, in the GUI's order), and how many items are logged. Text and `--md` print the same page; `--json` adds `progress`, `loggedCount`, `headings` and `todos`. MCP `get_project` returns the same Markdown.

### Add

```bash
things project add "Website Redesign"
things project add "Sprint 42" --area "Work" --when today
things project add "Q2 Planning" --todos $'Research\nDraft\nReview'
things project add "Website Redesign" --dry-run
```

### Update

Requires auth token.

```bash
things project update <title_or_id> --title "New name"
things project update <title_or_id> --deadline 2026-06-30
things project update <title_or_id> --area "Personal"
things project update <title_or_id> --append-notes "Updated brief attached"
things project update <title_or_id> --dry-run
```

### Complete, cancel, delete

```bash
things project complete <title_or_id>
things project cancel <title_or_id>
things project delete <title_or_id>
```

## Areas

```bash
things area list
things area list --json
things area show "Home"                # its to-dos in Things' order, then its open projects with progress
things area show "Home" --json         # {id, name, todos, projects}
things area add "Health"
things area rename "Health" "Wellness"
things area delete "Wellness"          # says what would go to the Trash, deletes nothing
things area delete "Wellness" --yes    # deletes it; the area can't be restored
things area add "TestArea" --dry-run
```

## Tags

```bash
things tag list
things tag list --json
things tag add "Errand"
things tag add "Home" --parent "Places"
things tag rename "Errand" "Errands"
things tag delete "Errands"            # says what carries the tag, deletes nothing
things tag delete "Errands" --yes      # deletes it; a tag can't be restored
```

## JSON command

Send a JSON array of create/update operations directly to Things. Full schema documented at [culturedcode.com](https://culturedcode.com/things/support/articles/2803573/).

```bash
# From file
things json --file plan.json

# Inline
things json --data '[{"type":"to-do","attributes":{"title":"Quick task","when":"today"}}]'

# From stdin
cat plan.json | things json

# Preview without executing
things json --file plan.json --dry-run

# Navigate to first created item
things json --file plan.json --reveal
```

Auth token is only required when the JSON contains `update` operations.

Example — create a project with headings and todos in one shot:

```json
[
  {
    "type": "project",
    "attributes": {
      "title": "Q2 Planning",
      "area": "Work",
      "items": [
        {"type": "heading", "attributes": {"title": "Research"}},
        {"type": "to-do", "attributes": {"title": "Market analysis", "when": "today"}},
        {"type": "to-do", "attributes": {"title": "Competitor review"}},
        {"type": "heading", "attributes": {"title": "Execution"}},
        {"type": "to-do", "attributes": {"title": "Draft proposal", "deadline": "2026-04-15"}}
      ]
    }
  }
]
```

## MCP server

`things mcp` runs a [Model Context Protocol](https://modelcontextprotocol.io) server over stdio, so Claude Code, Claude Desktop and other MCP clients can work with Things. It reads from the database and writes through the URL scheme, so writes need the auth token. Every write waits until Things shows each field it sent, then answers with the todo as it now is, or names what Things didn't apply; an unknown tag, project or area fails before anything is written. Nothing it offers deletes a todo.

| Tool | Does |
|---|---|
| `list_projects` / `list_areas` | Open projects; areas |
| `list_todos(project \| area \| view, tag?, include_completed?)` | Todo summaries in Things' order; `tag` alone lists every todo with that tag |
| `create_project(markdown)` | Creates a project with headings and todos from a document in `get_project`'s format, and answers with its page; the only way to make headings |
| `get_project(id)` | A project's page as Markdown, as `project show` prints it: progress, notes, open todos under their headings, logged count |
| `get_todo(id)` | One todo as a Markdown document, as `todo show` prints it |
| `write_todo(markdown)` | Replaces the todo with the document's `id`, or creates one without an `id` |
| `append_note(id, text)` | Adds to the end of the notes, after a blank line |
| `add_tag(id, tag)` / `remove_tag(id, tag)` | Changes one tag, keeping the others |
| `find(query, deep?)` | Lists, areas, projects, tags and to-dos by any part of their name, like Quick Find; `deep` adds notes, checklists and the Logbook, like Continue Search |
| `list_tags` | Every tag: id, name and parent |
| `schedule_todo(id, when?, deadline?)` | Changes when it starts (`today`, `evening`, `tomorrow`, `anytime`, `someday`, `YYYY-MM-DD`, with `@HH:MM` for a reminder) and its deadline (`""` removes it) |
| `move_todo(id, to, heading?)` | Moves it to the Inbox (through AppleScript, so the MCP host needs Automation access to Things) or to a project or area, optionally under a heading |
| `cancel_todo(id)` | Cancels it |
| `change_tags(id, add?, remove?)` | Adds and removes tags in one write; fails without writing if a tag to add doesn't exist |
| `complete_todo(id, note?, completed_at?)` | Ticks it off; `note` adds how it went as a paragraph, and `completed_at` files it on the day it was really done, in one write |
| `list_logbook(horizon? \| since? \| until?, project?, area?, tag?, status?, include_notes?)` | What was finished over a horizon (`last-week`, `2026-10`, `30d`, …) or between days, as `things logbook --md` prints it, notes included; the last 7 days by default. Long ranges are cut at whole days, newest first, at about 40 KB, with a note saying how to get the rest. Read-only |

`things setup claude` registers it with Claude Code, along with the [agent skill](#agent-skill). It uses the `things` on your `PATH`, such as Homebrew's `/opt/homebrew/bin/things`, which stays put across upgrades, and leaves a `things` server that's already registered alone. To register it by hand:

```bash
claude mcp add --scope user things -- /opt/homebrew/bin/things mcp
```

For Claude Desktop, add it to `~/Library/Application Support/Claude/claude_desktop_config.json`:

```json
{ "mcpServers": { "things": { "command": "/opt/homebrew/bin/things", "args": ["mcp"] } } }
```

The app that starts the server needs access to Things' data: allow it under **System Settings › Privacy & Security › Files & Folders**.

## Agent skill

The `things` skill teaches an agent the todo document, when to use each MCP tool, the CLI commands agents need most, and what to ask before changing (in [`skills/things/SKILL.md`](skills/things/SKILL.md)). It ships inside the binary, so the installed skill always matches the installed version; install it again after an upgrade.

```bash
things setup claude                            # the skill and the MCP server, for Claude Code
things skill install                           # just the skill, into ~/.claude/skills/things
things skill install --dir ~/.agents/skills    # for another agent: the folder it loads skills from
things skill show                              # print it
```

A workflow of your own, such as working a project's to-dos tagged Ready, fits in a skill of your own that leans on this one.

## Version

```bash
things version     # this build and the installed Things
things --version
```

## Shell completion

Homebrew installs completions for bash, zsh and fish. From source:

```bash
things completion zsh > "${fpath[1]}/_things"
```

`things completion --help` lists bash, fish and PowerShell too.

## Architecture

- **Writes**: URL scheme (`things:///`) via `open -g` — fast, preferred for all writes. AppleScript (`osascript -e`) fallback for what the URL scheme can't do or needs a token for: area and tag CRUD, delete, CLI complete/cancel and log completed. JXA sets the notes, status and date together for complete/cancel with `--note` or `--completed-at`, and is the integration tests' ground truth.
- **Reads**: SQLite database (read-only, ~7ms) — primary read path. Never written to.
- **Auth token**: `--auth-token` flag > `THINGS_AUTH_TOKEN` env > macOS Keychain > the Things database. Never stored in dotfiles.

## Releasing

Push a `v*` tag:

```bash
git tag v0.1.0 && git push origin v0.1.0
```

`.github/workflows/release.yml` fills in the version and the tarball's checksum in `packaging/homebrew/things-cli.rb` and commits the result to [danott/homebrew-tap](https://github.com/danott/homebrew-tap) as `Formula/things-cli.rb`. Edit the formula in this repo, not in the tap. The workflow needs a `HOMEBREW_TAP_TOKEN` secret: a fine-grained token with read and write access to the tap's contents.

## License

[MIT](LICENSE)
