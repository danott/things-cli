---
when: 
deadline: 
tags: 
list: things-cli
heading: Correctness
---

# Print the This Evening header only in the Today view

Only the Today view should print a This Evening header. Today every text and Markdown list prints one whenever an evening todo shows up, so the plain logbook, Anytime and project lists get headers that put the wrong todos under This Evening.

Priority 14 of 33 · Effort: S

## Why

The GUI shows This Evening only as a section of Today. Elsewhere the header is wrong, and plain text and Markdown give no sign of where the section ends. An agent reading Anytime or a project list would take every todo after the header as scheduled for tonight. In the plain logbook the header breaks finished work into made-up sections, which gets in the way of reading back what got done over a horizon.

## Today

`PrintTodosText` (internal/output/output.go:26-31) and `PrintTodosMarkdown` (:69-72) print the header whenever a todo is in the evening bucket and the one before isn't. Every list goes through them (internal/cmd/view.go:101,109; todo_list.go:96,104). Commit 2915a22 assumed "only Today items ever carry startBucket=1". That doesn't hold:

- Completed todos keep it. 14 logbook rows have startBucket = 1:

```
$ ./things logbook | grep -c '^This Evening$'
4
$ ./things logbook --all | grep -c '^This Evening$'
12
```

`logbook --md` goes through PrintLogbookMarkdown and is unaffected.

- The Anytime query (internal/things/db.go:272, `status = 0 AND start = 1`) and the project, area and tag lists (db.go:371, 398, 425) also return todos in today's This Evening, ordered by index. There were no open evening todos tonight to show this live, so a scratch test (`go test -overlay`, nothing written to the repo) fed the printer an index-ordered list:

```
  A

This Evening

  B (evening)
  C
  D

This Evening

  E (evening)
  F
```

C, D and F read as evening todos. Only the today query (db.go:251) sorts by startBucket, so only there is the header right. The TUI has the same check at internal/interactive/interactive.go:623.

## Change

Make the header opt-in:

```go
type ListOptions struct {
	Verbose       bool
	EveningHeader bool // the Today view only
}

func PrintTodosText(w io.Writer, todos []things.Todo, opts ListOptions)
func PrintTodosMarkdown(w io.Writer, todos []things.Todo, opts ListOptions)
```

- In view.go, set EveningHeader only for `today` without --morning or --evening. Other views and `todo list` pass false, and the printers then ignore StartBucket.
- Leave JSON alone; startBucket stays in the data. Fix the comment at internal/things/types.go:34, which says "Today view only".
- Add internal/output/output_test.go (the package only has logbook_markdown_test.go): a Today list with morning and evening todos gets one header above the first evening todo, in text and Markdown; the interleaved list above gets none; a list of completed evening todos gets none.
- If internal/interactive still exists, apply the same rule there. If “Remove the TUI and its custom-action config, keeping Log Completed” has landed, skip it.
- Out of scope: marking single evening todos in other lists (“Show This Evening, Someday, reminders and repeats as Things does”), and heading sections (output.go:33), which turn on when any todo in a list has a heading (“Order and group Anytime, Someday and Today by area and project”).

## Coordination

- This item and “Give logbook JSON and text the projects, checklists and days of --md” both change the plain logbook printer. If the parity item lands first (it gives the logbook its own printer), the evening-header item only has to fix Anytime, project and the other list views.

## Files

- `internal/output/output.go`
- `internal/output/output_test.go`
- `internal/cmd/view.go`
- `internal/cmd/todo_list.go`
- `internal/things/types.go`
- `internal/interactive/interactive.go`

- [ ] `things logbook --all | grep -c '^This Evening$'` prints 0 (it prints 12 today)
- [ ] `things today` prints This Evening once, above the first evening todo, in text and --md (covered by a unit test with mixed buckets)
- [ ] Anytime, `todo list --project/--area/--tag` and logbook lists never print This Evening, covered by unit tests in internal/output/output_test.go
- [ ] `--json` output is unchanged and still carries startBucket; the types.go:34 comment no longer says Today view only
- [ ] The TUI applies the same rule, or is gone
- [ ] go test ./... passes
