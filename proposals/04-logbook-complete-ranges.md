---
when: 
deadline: 
tags: 
list: things-cli
heading: Logbook
---

# Return every item in a logbook date range, with exact day bounds

`things logbook --since/--until` stops at 50 items unless you pass --all, and its end-of-day bound is off on DST days. Return the whole range, make --until run to the next local midnight, and reject ranges and offsets that can't work.

Priority 4 of 33 · Effort: S

## Why

The goal is to dump the logbook on different horizons and read how things went from the tasks themselves. Here a week holds 55 to 67 finished items, so every one-week dump gets cut, and nothing says so. In `--md` the cut day keeps its `## YYYY-MM-DD` heading, so the file looks complete. Named horizons (“Add named horizons to things logbook (last-week, this-month, 30d)”) and an MCP list_logbook tool will build on this range code, so it should be right first.

## Today

- `internal/things/db.go:478-481` sets the limit to 50 whether or not Since/Until are set. Only `--all` lifts it (`internal/cmd/view.go:74-76`).
  ```
  $ ./things logbook --since 2026-11-16 --md | grep -c '^- \['
  50
  $ ./things logbook --since 2026-11-16 --md --all | grep -c '^- \['
  64
  ```
  `## 2026-11-16` shows 1 of its 15 items, and stderr is empty. The weeks starting 2026-11-02 and 11-09 hold 55 and 67.
- `view.go:151` sets until to `midnight + 24h - 1s`, and `db.go:490` compares `t.stopDate <= ?`. A Go copy of that math in America/New_York ends `--until 2026-11-01` at 22:59:59 EST, which loses the last hour. It ends `--until 2026-03-08` at 2026-03-09 00:59:59 EDT, which adds an hour of the next day. All 186 stopDates in the DB have fractional seconds, so a stop at 23:59:59.5 falls outside the range.
- `./things logbook --md --offset -1 --limit 1` panics with `slice bounds out of range [-1:]` at `db.go:536`.
- `./things logbook --since 2026-11-22 --until 2026-11-16 --json` prints `null` and exits 0.
- No tests cover `buildLogbookOptions` or `ListLogbook`.

## Change

### Range parsing
Move the date parsing out of `buildLogbookOptions` (`view.go:134`) into a pure function in `internal/things`, for example:
```go
func ParseLogbookRange(since, until string, loc *time.Location) (from, to *time.Time, err error)
```
`from` is local midnight at the start of --since. `to` is local midnight at the start of the day after --until (`t.AddDate(0, 0, 1)`). If since is after until, return an error: `--since 2026-11-22 is after --until 2026-11-16`.

### Half-open bounds
In `ListLogbook`, change the filter to `t.stopDate < ?`. The same filter feeds `listFinishedProjects`. Note in `types.go:48` that `LogbookOptions.Until` is exclusive.

### No cap on ranges
In the command, when --since or --until is set and `--limit` wasn't passed, set `opts.Limit = -1`. A bare `things logbook` keeps its limit of 50 but asks for 51. If 51 come back, print 50 and write this to stderr:
```
logbook: showing the newest 50; pass --all, --limit or --since for more
```
An explicit `--limit` is followed as given, with no note.

### Flag checks
Reject a negative `--offset` or `--limit` with an error before the query runs. Printing `[]` for empty JSON is part of “Make every flag and argument work or fail, and emit [] for empty JSON”, not this change.

### Docs
In `--help`, describe --since and --until as "finished on or after/before this day". The README Logbook section should say that a range returns everything in it. The `--md` format stays the same.

## Files

- `internal/cmd/view.go`
- `internal/things/db.go`
- `internal/things/types.go`
- `internal/things/logbook_range.go`
- `internal/things/logbook_range_test.go`
- `README.md`

- [ ] `./things logbook --since 2026-11-16 --until 2026-11-22 --md` prints the same items as the same command with `--all`
- [ ] A bare `things logbook` still prints 50 items and writes one line to stderr when more exist
- [ ] Unit tests in America/New_York show `--until 2026-11-01` ending at 2026-11-02 00:00 EST and `--until 2026-03-08` ending at 2026-03-09 00:00 EDT, with a 23:59:59.5 stop inside the range
- [ ] `--since 2026-11-22 --until 2026-11-16` and `--offset -1` exit non-zero with a message and don't panic
- [ ] README Logbook section and `things logbook --help` updated (CLAUDE.md checked)
- [ ] go test ./... passes
