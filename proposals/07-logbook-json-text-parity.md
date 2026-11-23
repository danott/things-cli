---
when: 
deadline: 
tags: 
list: things-cli
heading: Logbook
---

# Give logbook JSON and text the projects, checklists and days of --md

Load finished projects and checklist items for every logbook format, not just --md, and give the plain-text logbook its own printer with a header per day. Agents reading JSON then see the whole record, and a terminal scan shows when things finished.

Priority 7 of 33 · Effort: M

## Why

Notes about how things went live inside the tasks, and the goal is to dump the logbook on different horizons. Checklists are part of that record, and JSON is what agents parse, yet JSON drops them. A finished project is a milestone the GUI Logbook shows as its own row; JSON and text never show it.

Plain text is for a quick human scan. Without days it can't show a horizon, and the Today printer's `This Evening` divider means nothing in the Logbook.

Two choices are deliberate:
- Todos of a finished project stay as their own rows on the day they finished. The GUI nests them inside the project, but `--md` lists them, and nesting would move work to the project's finish day.
- Rows stay title-only. Commit 8a52fed removed the project and area columns from `PrintTodosText` because they "added visual noise to every row".

## Today

- `internal/cmd/view.go:77-79` sets `opts.IncludeProjects = flagMarkdown && !flagJSON`. Without it, `ListLogbook` takes the short path at `internal/things/db.go:494-503`, which skips checklists and projects.
- `things logbook --all --json` gives 184 items, no `checklistItems`, no `isProject`. `--all --md` gives 186 items (2 finished projects) and 23 checklist lines.
- Text goes through the Today printer, `output.PrintTodosText` (`view.go:109`). `output.go:26-31` prints `This Evening` whenever a row's start bucket is evening. `things logbook --all` prints 184 rows, 11 `This Evening` dividers and no dates.
- `README.md:85` documents the gap: "the other formats leave out" projects and checklists.
- Read-only JXA, `lists.byName('Logbook').toDos`, returns 172 rows: the 2 projects and 170 todos. The 14 todos inside those projects aren't top-level rows. One project finished 2026-11-22; its 9 todos finished on two days, the first 2026-11-08.

## Change

### Data
- Delete `LogbookOptions.IncludeProjects` (`types.go:49-51`) and the short path (`db.go:494-503`). `ListLogbook` always loads checklists and finished projects, then applies offset and limit after the merge (`db.go:533-540`), so the default 50 counts project rows.
- Drop `view.go:77-79`. Update the `IsProject` comment at `types.go:38-39`.

### JSON
Same shape as now: todos gain `checklistItems`, finished projects appear with `"isProject": true`.

### Text
Add `output.PrintLogbookText(w, todos, verbose)` in `internal/output/logbook_text.go`, and call it from `view.go` for the logbook only:

```
Sun 2026-11-22

x Renew passport
x Kitchen Remodel (project)
- Plan the week

Sat 2026-11-21

x Call the bank
```

- One header per local day (`Mon 2006-01-02`), newest first, grouped with `logbookStopTime` so text and `--md` agree on days.
- `x` completed, `-` canceled, ` (project)` after a finished project's title.
- `-v` adds the id column through tabwriter, as now.
- No `This Evening` or heading dividers. Keep "No todos in logbook." when empty.

### Not changing
`--md` output, which the Logbook app imports. `ListTodos("logbook")` (`db.go:280`), used by the TUI. “Print the This Evening header only in the Today view” fixes the shared printer for the other views; this takes the logbook off it.

## Coordination

- “Print the This Evening header only in the Today view” and this item both change the plain logbook printer. If the parity item lands first (it gives the logbook its own printer), the evening-header item only has to fix Anytime, project and the other list views.

## Files

- `internal/cmd/view.go`
- `internal/things/db.go`
- `internal/things/types.go`
- `internal/output/logbook_text.go`
- `internal/output/logbook_text_test.go`
- `README.md`

- [ ] `things logbook --all --json` returns the same number of items as `--all --md` has top-level `- [x]`/`- [-]` rows, including finished projects with `"isProject": true`
- [ ] Todos with checklists carry `checklistItems` in `things logbook --all --json`
- [ ] `things logbook --all` prints a `Mon 2006-01-02` header per local day, newest first, and no `This Evening` lines
- [ ] `things logbook --all --md` output is byte-identical before and after the change
- [ ] `LogbookOptions.IncludeProjects` no longer exists and `ListLogbook` has one query path
- [ ] A unit test for `PrintLogbookText` covers day headers, canceled rows, a project row and an evening-bucket todo
- [ ] README.md:85 caveat removed and a text logbook example added (CLAUDE.md needs no change)
- [ ] go test ./... passes
