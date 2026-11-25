package things

import (
	"fmt"
	"strings"
	"time"
)

// Resolving a title or id
//
// Commands and MCP tools take a todo, project, area or tag by exact id or
// exact title. An id wins. A title has to name one live item: repeating
// templates are never picked, and among todos or projects with the title,
// open ones win over finished ones Things hasn't logged yet, which win over
// logged ones. More than one match in the winning tier is an error that
// lists them, so a write never lands on a guess.

// Match is one item a title resolved to.
type Match struct {
	ID     string
	Name   string
	Where  string // its project or area, for telling matches apart
	Status Status
	Stop   *time.Time // when it was completed or canceled
}

// pickMatch chooses among the non-template matches for a title, using
// logCutoff (TMSettings.manualLogDate) to tell unlogged from logged items.
func pickMatch(kind, title string, matches []Match, logCutoff time.Time) (*Match, error) {
	tiers := [3][]Match{}
	for _, m := range matches {
		switch {
		case m.Status == StatusOpen:
			tiers[0] = append(tiers[0], m)
		case m.Stop != nil && m.Stop.After(logCutoff):
			tiers[1] = append(tiers[1], m)
		default:
			tiers[2] = append(tiers[2], m)
		}
	}
	for i, tier := range tiers {
		if len(tier) == 1 {
			return &tier[0], nil
		}
		if len(tier) > 1 {
			state := [3]string{"open", "recently finished", "logged"}[i]
			var list []string
			for j, m := range tier {
				if j == 5 {
					list = append(list, fmt.Sprintf("and %d more", len(tier)-5))
					break
				}
				where := m.Where
				if where == "" {
					where = "no list"
				}
				list = append(list, fmt.Sprintf("%s (%s)", m.ID, where))
			}
			return nil, fmt.Errorf("%q matches %d %s %ss: %s; pass an id", title, len(tier), state, kind, strings.Join(list, ", "))
		}
	}
	return nil, nil
}

// notFound is the error for a title nothing matched, with a did-you-mean
// when one of names is close.
func notFound(kind, title string, names []string) error {
	if guess := closest(title, names); guess != "" {
		return fmt.Errorf("no %s titled %q; did you mean %q?", kind, title, guess)
	}
	return fmt.Errorf("no %s titled %q", kind, title)
}

// closest returns the name equal to title ignoring case, or else the first
// within edit distance 2, or "".
func closest(title string, names []string) string {
	lower := strings.ToLower(title)
	for _, n := range names {
		if strings.ToLower(n) == lower {
			return n
		}
	}
	for _, n := range names {
		if editDistance(lower, strings.ToLower(n)) <= 2 {
			return n
		}
	}
	return ""
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if d := len(ra) - len(rb); d > 2 || d < -2 {
		return 3 // further than closest cares about
	}
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// logCutoff is TMSettings.manualLogDate: items finished at or before it
// have been moved to the Logbook.
func (d *DB) logCutoff() (time.Time, error) {
	var v *float64
	if err := d.db.QueryRow(`SELECT manualLogDate FROM TMSettings LIMIT 1`).Scan(&v); err != nil {
		return time.Time{}, fmt.Errorf("read log cutoff: %w", err)
	}
	if v == nil {
		return time.Time{}, nil
	}
	return unixToTime(*v), nil
}

func (d *DB) names(query string, args ...any) ([]string, error) {
	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// resolveTodoID returns the id of the todo titleOrID names.
func (d *DB) resolveTodoID(titleOrID string) (string, error) {
	rows, err := d.db.Query(todosQuery+` AND t.uuid = ? GROUP BY t.uuid`, titleOrID)
	if err != nil {
		return "", err
	}
	byID, err := d.scanTodos(rows)
	rows.Close()
	if err != nil {
		return "", err
	}
	if len(byID) == 1 {
		return titleOrID, nil
	}

	rows, err = d.db.Query(todosQuery+` AND t.title = ? AND t.rt1_recurrenceRule IS NULL GROUP BY t.uuid`, titleOrID)
	if err != nil {
		return "", err
	}
	todos, err := d.scanTodos(rows)
	rows.Close()
	if err != nil {
		return "", err
	}
	var matches []Match
	for _, t := range todos {
		where := t.ProjectName
		if where == "" {
			where = t.AreaName
		}
		stop := t.CompletionDate
		if stop == nil {
			stop = t.CancellationDate
		}
		matches = append(matches, Match{ID: t.ID, Name: t.Name, Where: where, Status: t.Status, Stop: stop})
	}
	cutoff, err := d.logCutoff()
	if err != nil {
		return "", err
	}
	m, err := pickMatch("todo", titleOrID, matches, cutoff)
	if err != nil {
		return "", err
	}
	if m != nil {
		return m.ID, nil
	}
	names, err := d.names(`SELECT t.title FROM TMTask t WHERE t.type = 0 AND t.status = 0 AND t.trashed = 0 AND t.rt1_recurrenceRule IS NULL`)
	if err != nil {
		return "", err
	}
	return "", notFound("todo", titleOrID, names)
}

// resolveProjectID returns the id of the live project titleOrID names.
func (d *DB) resolveProjectID(titleOrID string) (string, error) {
	rows, err := d.db.Query(`
		SELECT t.uuid, COALESCE(t.title, ''), t.status, t.stopDate, COALESCE(a.title, '')
		FROM TMTask t LEFT JOIN TMArea a ON t.area = a.uuid
		WHERE t.type = 1 AND t.trashed = 0 AND t.rt1_recurrenceRule IS NULL AND (t.uuid = ? OR t.title = ?)`,
		titleOrID, titleOrID)
	if err != nil {
		return "", err
	}
	var matches []Match
	for rows.Next() {
		var m Match
		var status int
		var stop *float64
		if err := rows.Scan(&m.ID, &m.Name, &status, &stop, &m.Where); err != nil {
			rows.Close()
			return "", err
		}
		if m.ID == titleOrID {
			rows.Close()
			return m.ID, nil
		}
		m.Status = dbStatusToStatus(status)
		if stop != nil {
			st := unixToTime(*stop)
			m.Stop = &st
		}
		matches = append(matches, m)
	}
	rows.Close()
	cutoff, err := d.logCutoff()
	if err != nil {
		return "", err
	}
	m, err := pickMatch("project", titleOrID, matches, cutoff)
	if err != nil {
		return "", err
	}
	if m != nil {
		return m.ID, nil
	}
	names, err := d.names(`SELECT title FROM TMTask WHERE type = 1 AND status = 0 AND trashed = 0`)
	if err != nil {
		return "", err
	}
	return "", notFound("project", titleOrID, names)
}

// resolveNamed resolves an area or tag: an id, or a title exactly one has.
func (d *DB) resolveNamed(kind, table, titleOrID string) (id, name string, err error) {
	rows, err := d.db.Query(`SELECT uuid, title FROM `+table+` WHERE uuid = ? OR title = ?`, titleOrID, titleOrID)
	if err != nil {
		return "", "", err
	}
	var ids, titles []string
	for rows.Next() {
		var i, t string
		if err := rows.Scan(&i, &t); err != nil {
			rows.Close()
			return "", "", err
		}
		if i == titleOrID {
			rows.Close()
			return i, t, nil
		}
		ids, titles = append(ids, i), append(titles, t)
	}
	rows.Close()
	switch len(ids) {
	case 1:
		return ids[0], titles[0], nil
	case 0:
		names, err := d.names(`SELECT title FROM ` + table)
		if err != nil {
			return "", "", err
		}
		return "", "", notFound(kind, titleOrID, names)
	default:
		return "", "", fmt.Errorf("%d %ss are named %q: %s; pass an id", len(ids), kind, titleOrID, strings.Join(ids, ", "))
	}
}

// ResolveArea returns the area titleOrID names: its id, or its exact name
// when no other area shares it.
func (d *DB) ResolveArea(titleOrID string) (*Area, error) {
	id, name, err := d.resolveNamed("area", "TMArea", titleOrID)
	if err != nil {
		return nil, err
	}
	return &Area{ID: id, Name: name}, nil
}

// ResolveTag returns the tag titleOrID names: its id, or its exact name when
// no other tag shares it.
func (d *DB) ResolveTag(titleOrID string) (*Tag, error) {
	id, name, err := d.resolveNamed("tag", "TMTag", titleOrID)
	if err != nil {
		return nil, err
	}
	return &Tag{ID: id, Name: name}, nil
}
