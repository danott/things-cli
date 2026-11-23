# things-cli audit proposals

These 33 proposals come from an audit on 2026-11-22. Seven independent lenses looked at GUI parity, write capabilities, the logbook-horizons workflow, focus, correctness, agent ergonomics and polish. Their findings were merged and deduplicated, then each proposal was checked against the code, the Things APIs and the real database (read-only). A last pass looked for gaps and for proposals that overlap.

The audit changed no code. Each `NN-*.md` file is one Things to-do in the same Markdown that `things todo add --edit` reads:

- The frontmatter puts it in the `things-cli` project, under a heading for its theme.
- The `# Title` becomes the to-do's title.
- The notes cover Why, Today (with file:line evidence), Change, Coordination and Files.
- The `- [ ]` lines become the checklist, and together they say when the to-do is done.

Each to-do's notes say "Priority N of 33", because Things may not keep the order the files are added in.

## Import

1. Create the project and its headings. Creates don't need the auth token.

```bash
things json --data '[{"type":"project","attributes":{"title":"things-cli","items":[{"type":"heading","attributes":{"title":"Logbook"}},{"type":"heading","attributes":{"title":"Agents & MCP"}},{"type":"heading","attributes":{"title":"Correctness"}},{"type":"heading","attributes":{"title":"Focus"}},{"type":"heading","attributes":{"title":"GUI parity"}},{"type":"heading","attributes":{"title":"Polish"}}]}}]'
```

2. Import every proposal. The CLI can only read a Markdown to-do through `$EDITOR` for now, so `tee` stands in as the editor and copies stdin into the editor's temp file. Proposal 18 replaces this with `things todo add --file`.

```bash
for f in proposals/[0-9][0-9]-*.md; do VISUAL=tee things todo add --edit < "$f" > /dev/null; sleep 0.3; done
```

To import a single proposal, or to preview the URL first:

```bash
VISUAL=tee things todo add --edit --dry-run < proposals/04-logbook-complete-ranges.md | tail -1
```

3. Tag the ones you want built `Ready`, and `/work-things-project things-cli` will take them one at a time.

## Proposals

| # | Proposal | Heading | Effort |
|---|---|---|---|
| 1 | [Redact the auth token in --dry-run and print the exact AppleScript](01-safe-exact-dry-run.md) | Correctness | S |
| 2 | [Keep the skill, README and MCP instructions in step with the server](02-skill-tools-in-step.md) | Agents & MCP | S |
| 3 | [Fix docs drift, report the build version, and drop stale files](03-docs-and-repo-hygiene.md) | Polish | S |
| 4 | [Return every item in a logbook date range, with exact day bounds](04-logbook-complete-ranges.md) | Logbook | S |
| 5 | [Add named horizons to things logbook (last-week, this-month, 30d)](05-logbook-named-horizons.md) | Logbook | M |
| 6 | [Add a read-only MCP list_logbook tool for horizon reviews](06-mcp-list-logbook.md) | Logbook | M |
| 7 | [Give logbook JSON and text the projects, checklists and days of --md](07-logbook-json-text-parity.md) | Logbook | M |
| 8 | [Resolve titles and ids one way in every command; refuse ambiguity](08-resolve-title-or-id.md) | Correctness | M |
| 9 | [Add things todo note, appending a paragraph as MCP append_note does](09-cli-append-note.md) | Logbook | S |
| 10 | [Let todo complete take the how-it-went note and a completion date](10-complete-with-note.md) | Logbook | M |
| 11 | [Let todo add and write_todo create todos that are already done](11-log-finished-work.md) | Logbook | M |
| 12 | [Scope the logbook by project, area, tag and status, with area context](12-logbook-scopes.md) | Logbook | M |
| 13 | [Remove the TUI and its custom-action config, keeping Log Completed](13-remove-tui.md) | Focus | S |
| 14 | [Print the This Evening header only in the Today view](14-evening-header-today-only.md) | Correctness | S |
| 15 | [Make todo show --md the same round-trip document get_todo returns](15-one-todo-document.md) | Correctness | S |
| 16 | [Make the Markdown round-trip lossless for checklists and notes](16-lossless-markdown-roundtrip.md) | Correctness | M |
| 17 | [Make document write-back send only what changed, including clears](17-write-back-sends-diff.md) | Correctness | M |
| 18 | [Add --file and stdin Markdown input to todo add and todo update](18-todo-file-import.md) | Agents & MCP | M |
| 19 | [Read the auth token from the Things database when none is set](19-auth-token-db-fallback.md) | Agents & MCP | S |
| 20 | [Confirm CLI and MCP todo writes in the DB and name what didn't apply](20-confirm-every-write.md) | Agents & MCP | L |
| 21 | [Add single-purpose MCP edits: schedule, move, cancel, change tags](21-single-purpose-edits.md) | Agents & MCP | M |
| 22 | [Make tag delete and area delete show what they'd remove, and need --yes](22-guard-irreversible-deletes.md) | Correctness | S |
| 23 | [Share one tag-aware list filter between the CLI and MCP list_todos](23-shared-list-filter.md) | Agents & MCP | M |
| 24 | [Show This Evening, Someday, reminders and repeats as Things does](24-when-vocabulary.md) | GUI parity | M |
| 25 | [Make every flag and argument work or fail, and emit [] for empty JSON](25-strict-cli-surface.md) | Polish | M |
| 26 | [Delete dead helpers and move JXA readers into integration tests](26-trim-dead-code.md) | Focus | S |
| 27 | [Test the SQL views and CLI commands without Things running](27-offline-test-harness.md) | Correctness | L |
| 28 | [Make project show and a new area show mirror the GUI pages](28-project-area-pages.md) | GUI parity | L |
| 29 | [Create projects with headings from Markdown, and reopen or copy them](29-project-writes.md) | GUI parity | L |
| 30 | [Date repeating todos and add Tomorrow, Deadlines and Repeating views](30-date-views.md) | GUI parity | L |
| 31 | [Order and group Anytime, Someday and Today by area and project](31-sidebar-grouping.md) | GUI parity | L |
| 32 | [Make Trash match the GUI: projects, no cap, openable items, empty](32-trash-like-gui.md) | GUI parity | M |
| 33 | [Add things find, grouped like the GUI's Quick Find](33-quick-find.md) | GUI parity | M |

## Why this order

- Dry-run redaction is first because every later change gets previewed with `--dry-run`, and today that prints the auth token.
- The skill and doc fixes come next, so agents working the queue read accurate docs. CLAUDE.md names a TUI package that doesn't exist.
- Then the logbook chain: complete ranges, named horizons, MCP `list_logbook`, then format parity.
- Then the title-or-id resolver, then the write side of the how-it-went notes: `todo note`, complete with a note, and logging work that's already done.
- Removing the TUI comes before the Markdown round-trip fixes, so those fixes have less code to touch. Proposals 15, 16, 17, 24 and 18 all edit the same parser, so do them in that order.
- GUI parity and search come last. They're the biggest and the least urgent.

## Considered and left out

- **Summary counts for a horizon.** The workflow is about reading notes, not counting them, and the Logbook importer doesn't allow summaries in `--md`.
- **Flagging items that aren't logged yet (`manualLogDate`).** This affects no rows here, and for a `today` horizon the right default is to include them.
- **Loading checklists only for the chosen horizon.** `logbook --all --md` already takes 8 ms.
- **Tag hierarchy and inherited tags.** This database has no parent tags and no project or area tags, so nothing could be checked. Proposal 23's tag helper is the place to add them later.
- **Renaming CLI JSON keys to match the MCP and frontmatter names.** It breaks every `--json` consumer for a moderate gain. Proposal 24 adds the missing scheduling fields instead.
- **`todo check` / `todo uncheck`.** Proposal 18 and MCP `write_todo` already carry each item's completion through `- [x]` lines. Each such write replaces the whole checklist and re-dates every ticked item, but Things' JSON command can't tick one item alone either.
- **Shell completion of names.** It only helps humans.

## Checked on throwaway to-dos

This was checked on 2026-11-23. The throwaways are in the Trash now.

- `things:///update` works on completed and canceled to-dos. `append-notes` (URL or JSON) adds a single line break, and the status and completion date stay as they were. Proposals 9 and 10 rely on this.
- In the URL scheme, `completion-date` needs a zone (`…Z` or `…-05:00`). A date alone, a time without a zone, or a future time is ignored without an error: `update` leaves the date, and `add` logs the to-do at the time of the write. With a zone, it works on `update` (also in the same URL as `completed=true`) and on `add` with `completed` or `canceled`. Proposals 10 and 11 send RFC3339 with an offset for this reason.
- In JXA, setting `completionDate` and `cancellationDate` sticks. That's the path proposal 10 takes for the CLI.
- New bug: `things todo delete` fails on completed and canceled to-dos. A move to the Trash works, and proposal 22 now covers it. `project delete` works on a completed project.
- A `things:///json` create honours `completed`, `canceled` and a zoned `completion-date`, and `completed` or `canceled` on checklist items (proposals 11 and 16). A future date logs the to-do now.
- In `things:///json`, a `completion-date` without a zone makes Things drop the **whole payload**, creates and updates alike, and `things json` still exits 0 (proposal 20).
- Re-sending `completed` or `canceled` keeps the completion date. Re-sending the checklist replaces every item with a new id and re-dates ticked items (proposal 17).
- `delete tag id` works, and so does `delete area id` on an empty area (proposal 22). What deleting an area does to its contents still comes from Cultured Code's docs. Duplicating a project keeps its headings, to-dos and checklists (proposal 29).
- Things' Today list shows Inbox to-dos whose deadline is today or past, and `things today` doesn't (proposal 30). Anytime and Someday to-dos with today's deadline didn't appear in the seconds after they were made; whether they do after a day change is unverified.

## Not verified

- When Things isn't running, an MCP write can take longer than the 5 s wait while Things launches. A create then reports failure, and retrying risks a duplicate. Proposal 20 now says how to wait for it.
- How repeating to-dos take these writes (proposals 10 and 17). Things' URL scheme, JSON and AppleScript can't make a to-do repeat, and the check couldn't drive the GUI (System Events wasn't allowed to control Things). To check it, make a throwaway to-do repeat in the GUI. Then, on one of its instances, run `things todo update <instance-id> --append-notes x`, `things todo complete <instance-id>` (the JXA path proposal 10 keeps), and `things json` with a `to-do` update that sets `"completed": true` and a zoned `"completion-date"`.
- Whether Anytime and Someday to-dos move into Today on their deadline day (proposal 30). It needs a throwaway left across a day change.
