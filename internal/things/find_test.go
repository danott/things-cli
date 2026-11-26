package things

import (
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
	f.Task(thingstest.Task{UUID: "t1", Title: "Visit the café", Start: 1})
	f.Task(thingstest.Task{UUID: "t2", Title: "Groceries", Notes: "stop by the cafe", Start: 1})
	f.Task(thingstest.Task{UUID: "t3", Title: "Errands", Start: 1})
	f.ChecklistItem("c", "t3", "Café beans", 0, 0)
	f.Task(thingstest.Task{UUID: "done", Title: "Old café", Status: thingstest.Completed, Start: 1, Stop: f2now()})
	f.Task(thingstest.Task{UUID: "binned", Title: "Trashed cafe", Start: 1, Trashed: true})
	db := openFixture(t, f)

	r, err := db.Find("cafe", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Areas) != 1 || len(r.Projects) != 1 || len(r.Tags) != 1 || len(r.Todos) != 1 || r.Todos[0].ID != "t1" || len(r.More) != 0 {
		t.Errorf("names only = %+v", r)
	}
	r, _ = db.Find("cafe", true)
	got := map[string]string{}
	for _, m := range r.More {
		got[m.ID] = m.Matched
	}
	if got["t2"] != "notes" || got["t3"] != "checklist" || got["done"] != "name" || got["binned"] != "" || len(got) != 3 {
		t.Errorf("deep = %v", got)
	}
	if r, _ := db.Find("tod", false); len(r.Lists) != 1 || r.Lists[0].Name != "Today" {
		t.Errorf("lists = %+v", r.Lists)
	}
}

func f2now() time.Time { return time.Now().Add(-time.Hour) }
