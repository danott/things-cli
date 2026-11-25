package things

import (
	"strings"
	"testing"
	"time"
)

func TestPickMatchTiers(t *testing.T) {
	cutoff := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	logged := time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
	recent := time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)
	open := func(id string) Match { return Match{ID: id, Status: StatusOpen, Where: "Home"} }
	done := func(id string, at time.Time) Match { return Match{ID: id, Status: StatusCompleted, Stop: &at} }

	cases := []struct {
		name    string
		matches []Match
		want    string // the id, or an error substring
	}{
		// Repeating instances: logged copies and one open instance. The
		// template itself never reaches pickMatch (SQL leaves it out).
		{"open instance beats logged copies", []Match{done("l1", logged), done("l2", logged), open("o")}, "o"},
		{"two open is ambiguous", []Match{open("o1"), open("o2"), done("l", logged)}, `matches 2 open todos: o1 (Home), o2 (Home); pass an id`},
		{"unlogged beats logged", []Match{done("l", logged), done("r", recent)}, "r"},
		{"two unlogged is ambiguous", []Match{done("r1", recent), done("r2", recent)}, "2 recently finished todos"},
		{"one logged", []Match{done("l", logged)}, "l"},
		{"two logged is ambiguous", []Match{done("l1", logged), done("l2", logged)}, "2 logged todos"},
	}
	for _, c := range cases {
		m, err := pickMatch("todo", "X", c.matches, cutoff)
		switch {
		case err != nil:
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: error %q, want %q", c.name, err, c.want)
			}
		case m == nil || m.ID != c.want:
			t.Errorf("%s: got %+v, want %s", c.name, m, c.want)
		}
	}
	if m, err := pickMatch("todo", "X", nil, cutoff); m != nil || err != nil {
		t.Errorf("no matches = %v, %v", m, err)
	}

	var many []Match
	for range 7 {
		many = append(many, open("o"))
	}
	if _, err := pickMatch("todo", "X", many, cutoff); err == nil || !strings.Contains(err.Error(), "and 2 more") {
		t.Errorf("long list = %v", err)
	}
}

func TestNotFoundSuggests(t *testing.T) {
	names := []string{"things-cli", "Groceries"}
	for title, want := range map[string]string{
		"Ottonomous": `no project titled "Ottonomous"`,
		"THINGS-CLI": `did you mean "things-cli"?`,
		"thing-cli":  `did you mean "things-cli"?`,
		"Grocerise":  `did you mean "Groceries"?`,
	} {
		if got := notFound("project", title, names).Error(); !strings.Contains(got, want) {
			t.Errorf("notFound(%q) = %q, want %q", title, got, want)
		}
	}
	if got := notFound("project", "Ottonomous", names).Error(); strings.Contains(got, "did you mean") {
		t.Errorf("no near miss, got %q", got)
	}
}
