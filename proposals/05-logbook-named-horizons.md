---
when: 
deadline: 
tags: 
list: things-cli
heading: Logbook
---

# Add named horizons to things logbook (last-week, this-month, 30d)

Let `things logbook` take a horizon such as `last-week`, `this-month`, `30d` or `2026-10`. It resolves to exact local dates, and the week starts on the day the user's calendar uses. An unknown word fails instead of quietly returning this week's items.

Priority 5 of 33 · Effort: M · Depends on: “Return every item in a logbook date range, with exact day bounds”

## Why

The goal is to dump the logbook on different horizons to review the notes kept inside finished tasks. Today that takes absolute dates and knowing which day the week starts on. A guessed word is accepted silently, so an agent asked for last week gets this week's items and reports them as last week. Named horizons make each review one word. Putting the resolver in `internal/things` lets MCP list_logbook use the same words.

## Today

- `internal/cmd/view.go:28-31` sets no `Args`, so any extra word is ignored. On Sunday 2026-11-22, `./things logbook last-week --json` exits 0 with 50 items dated 2026-11-16 to 2026-11-22, all from this week. Monday 2026-11-09 to Sunday 2026-11-15 actually holds 67.
- `view.go:139-153` parses --since/--until only as `2006-01-02`. `./things logbook --since today` gives `--since: invalid date "today" (want YYYY-MM-DD)`, exit 1.
- Week start: `defaults read -g AppleFirstWeekday` gives `{ gregorian = 2; }` (Monday), but `AppleLocale` is en_US, whose default is Sunday. When the key is unset, the locale decides. `CFCalendarGetFirstWeekday(CFCalendarCopyCurrent())` returns 2 here and handles both cases (tried in a scratch cgo program).
- `view.go:152` ends --until with `Add(24*time.Hour - time.Second)`, so `--until 2026-11-01` (the day DST ends) stops at 22:59:59.

## Change

### Grammar
`things logbook [HORIZON]` with `Args: cobra.MaximumNArgs(1)`:

- `today`, `yesterday`
- `this-week`, `last-week`, `this-month`, `last-month`, `this-year`, `last-year`
- `Nd`: N days ending today, today included (`7d`, `30d`)
- `YYYY-MM-DD`, `YYYY-MM`, `YYYY`: that day, month or year

No quarters, ISO weeks or `Nw` for now. --since and --until also accept any horizon: --since uses its first day and --until its last (`--since last-month --until yesterday`). A horizon combined with --since, --until, --gui or -i is an error. An unknown horizon is an error that lists the accepted forms.

### Code
- `internal/things/horizon.go`: a pure `ResolveHorizon(spec string, now time.Time, weekStart time.Weekday) (start, end time.Time, label string, err error)`. It returns a half-open local range built with `time.Date` and `AddDate`, never `Add(24*time.Hour)`.
- `internal/things/calendar_darwin.go`: `FirstWeekday() time.Weekday` via cgo `CFCalendarGetFirstWeekday`. CGO is already required. No `--week-start` flag.
- `view.go`: turn the positional or the flags into `LogbookOptions`, using the half-open bounds and uncapped ranges from “Return every item in a logbook date range, with exact day bounds”.
- Text output starts with the range: `Last week: 2026-11-09 – 2026-11-15`. An empty range prints `Nothing in the logbook for last week (2026-11-09 – 2026-11-15).` `--json` stays an array. `--md` keeps `# Logbook`, which is what Logbook's `MarkdownExporter.swift:35` writes, so Logbook needs no change.
- `horizon_test.go`: table tests for every form, Sunday and Monday week starts, a Sunday `now`, year boundaries, and the DST days 2026-03-08 and 2026-11-01.
- README: add `things logbook last-week --md`, `things logbook 2026-10 --md` and `things logbook 30d` next to the examples at README.md:74-80.

## Files

- `internal/cmd/view.go`
- `internal/things/horizon.go`
- `internal/things/horizon_test.go`
- `internal/things/calendar_darwin.go`
- `README.md`
- `CLAUDE.md`

- [ ] On Sunday 2026-11-22 with a Monday week start, `things logbook last-week` lists exactly the 67 items finished 2026-11-09 through 2026-11-15, under a `Last week: 2026-11-09 – 2026-11-15` line
- [ ] `things logbook fortnight` and `things logbook a b` exit non-zero, and the first lists the accepted forms
- [ ] `things logbook last-week --since 2026-01-01` exits non-zero
- [ ] `things logbook --since last-month --until yesterday --md` works, and --md output still starts with `# Logbook`
- [ ] Unit tests in horizon_test.go cover every form, Sunday and Monday week starts, year boundaries and both 2026 DST days
- [ ] README and CLAUDE.md updated (README examples; CLAUDE.md names horizon.go as where horizons resolve)
- [ ] go test ./... passes
