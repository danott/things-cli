package things

import (
	"strings"
	"testing"
	"time"

	"github.com/danott/things-cli/internal/things/thingstest"
)

func TestMatches(t *testing.T) {
	cases := []struct {
		query, text string
		want        bool
	}{
		{"cafe", "Café run", true},
		{"CAFÉ", "the cafe", true},
		{"tod", "Today", true},
		{"führ", "Café Führer", true},
		{"fuhr", "Café Führer", true},
		{"ram", "Program", true},
		{"zzz", "Today", false},
		{"  ", "Today", false},
	}
	for _, c := range cases {
		if got := Matches(c.query, c.text); got != c.want {
			t.Errorf("Matches(%q, %q) = %v", c.query, c.text, got)
		}
	}
}

func TestFind(t *testing.T) {
	f := thingstest.New(t)
	f.Area("a", "Café life", 0)
	f.Tag("g", "cafe-tag", "")
	f.Task(thingstest.Task{UUID: "p", Title: "Cafe opening", Type: thingstest.Project, Start: 1})
	f.Task(thingstest.Task{UUID: "h", Title: "Cafe heading", Type: thingstest.Heading, Project: "p"})
	f.Task(thingstest.Task{UUID: "t1", Title: "Visit the café", Start: 1})
	f.Task(thingstest.Task{UUID: "t2", Title: "Groceries", Notes: "stop by the cafe", Start: 1})
	f.Task(thingstest.Task{UUID: "t3", Title: "Errands", Start: 1})
	f.ChecklistItem("c", "t3", "Café beans", 0, 0)
	f.Task(thingstest.Task{UUID: "tmpl", Title: "Weekly cafe", Start: 2, Repeating: true})
	f.Task(thingstest.Task{UUID: "recent", Title: "Cafe call", Status: thingstest.Completed, Start: 1, Stop: time.Now().Add(-time.Hour)})
	f.Task(thingstest.Task{UUID: "old", Title: "Old café", Status: thingstest.Completed, Start: 1, Stop: time.Now().AddDate(0, 0, -5)})
	f.Task(thingstest.Task{UUID: "binned", Title: "Trashed cafe", Start: 1, Trashed: true})
	f.LogCutoff(time.Now().AddDate(0, 0, -1))
	db := openFixture(t, f)

	r, err := db.Find("afe", false) // mid-word, as Quick Find matches
	if err != nil {
		t.Fatal(err)
	}
	var todos []string
	for _, td := range r.Todos {
		todos = append(todos, td.ID)
	}
	if len(r.Areas) != 1 || len(r.Projects) != 1 || len(r.Tags) != 1 || strings.Join(todos, ",") != "t1,tmpl,recent" || len(r.Logbook) != 0 {
		t.Errorf("Quick Find = %+v, todos %v", r, todos)
	}

	r, _ = db.Find("cafe", true)
	got := map[string]string{}
	for _, td := range r.Todos {
		got[td.ID] = td.Matched
	}
	if got["t2"] != "notes" || got["t3"] != "checklist" || got["t1"] != "name" || got["binned"] != "" || got["h"] != "" {
		t.Errorf("Continue Search todos = %v", got)
	}
	if len(r.Logbook) != 1 || r.Logbook[0].ID != "old" {
		t.Errorf("Continue Search logbook = %+v", r.Logbook)
	}
	if r, _ := db.Find("tod", false); len(r.Lists) != 1 || r.Lists[0].Name != "Today" {
		t.Errorf("lists = %+v", r.Lists)
	}
}
