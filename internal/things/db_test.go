package things

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danott/things-cli/internal/things/thingstest"
)

func openFixture(t *testing.T, f *thingstest.DB) *DB {
	t.Helper()
	db, err := OpenDBAt(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func idsOf(todos []Todo) []string {
	var out []string
	for _, t := range todos {
		out = append(out, t.ID)
	}
	return out
}

// fixture is a small Things library: an area with a project, a heading, a
// trashed project, todos across the views, and some finished ones.
func fixture(t *testing.T) *DB {
	f := thingstest.New(t)
	now := time.Now()
	f.Area("area", "Home", 0)
	f.Tag("ready", "Ready", "")
	f.Tag("work", "Work", "")
	f.Task(thingstest.Task{UUID: "proj", Title: "Kitchen", Type: thingstest.Project, Area: "area", Start: 1})
	f.Task(thingstest.Task{UUID: "head", Title: "Tiles", Type: thingstest.Heading, Project: "proj"})
	f.Task(thingstest.Task{UUID: "gone", Title: "Old project", Type: thingstest.Project, Trashed: true, Start: 1})

	f.Task(thingstest.Task{UUID: "inbox1", Title: "Inbox one", Start: 0})
	f.Task(thingstest.Task{UUID: "eve", Title: "Evening", Start: 1, StartDate: thingstest.Days(0), StartBucket: 1, TodayIndex: 0})
	f.Task(thingstest.Task{UUID: "morn2", Title: "Morning two", Start: 1, StartDate: thingstest.Days(0), TodayIndex: 2})
	f.Task(thingstest.Task{UUID: "morn1", Title: "Morning one", Start: 1, StartDate: thingstest.Days(-1), TodayIndex: 1})
	f.Task(thingstest.Task{UUID: "later", Title: "Later", Start: 1, StartDate: thingstest.Days(3)})
	f.Task(thingstest.Task{UUID: "tmrw", Title: "Tomorrow", Start: 1, StartDate: thingstest.Days(1)})
	f.Task(thingstest.Task{UUID: "any1", Title: "Anytime one", Start: 1, Project: "proj", Index: 2})
	f.Task(thingstest.Task{UUID: "any2", Title: "Anytime two", Start: 1, Heading: "head", Index: 1})
	f.Task(thingstest.Task{UUID: "some", Title: "Someday", Start: 2})
	f.Task(thingstest.Task{UUID: "tmpl", Title: "Repeats", Start: 2, Repeating: true, TodayIndexReferenceDate: thingstest.Days(5)})
	f.Task(thingstest.Task{UUID: "hidden", Title: "In trashed project", Start: 1, Project: "gone"})
	f.Task(thingstest.Task{UUID: "binned", Title: "Binned", Start: 1, Trashed: true})

	f.Task(thingstest.Task{UUID: "done1", Title: "Done one", Status: thingstest.Completed, Start: 1, Project: "proj", Stop: now.AddDate(0, 0, -1)})
	f.Task(thingstest.Task{UUID: "done2", Title: "Done two", Status: thingstest.Canceled, Start: 1, Stop: now.AddDate(0, 0, -3)})
	f.Task(thingstest.Task{UUID: "done3", Title: "Done three", Status: thingstest.Completed, Start: 1, Stop: now.AddDate(0, 0, -10)})
	f.Task(thingstest.Task{UUID: "dup1", Title: "Same", Start: 1})
	f.Task(thingstest.Task{UUID: "dup2", Title: "Same", Start: 1})
	f.LogCutoff(now.AddDate(0, 0, -2))

	f.TaskTag("any1", "ready")
	f.TaskTag("any1", "work")
	f.TaskTag("any2", "work")
	f.ChecklistItem("c1", "any1", "Measure", 3, 0)
	return openFixture(t, f)
}

func TestViews(t *testing.T) {
	db := fixture(t)
	cases := map[string][]string{
		"inbox":         {"inbox1"},
		"today":         {"morn2", "morn1", "eve"}, // newer start dates first, then todayIndex
		"today-morning": {"morn2", "morn1"},
		"today-evening": {"eve"},
		"upcoming":      {"tmrw", "later", "tmpl"},
		"tomorrow":      {"tmrw"},
		"someday":       {"some"},
		"trash":         {"binned", "gone"}, // trashed todos and projects, newest first
	}
	for view, want := range cases {
		got, err := db.ListTodos(view)
		if err != nil {
			t.Fatalf("%s: %v", view, err)
		}
		if !slices.Equal(idsOf(got), want) {
			t.Errorf("%s = %v, want %v", view, idsOf(got), want)
		}
	}
	anytime, _ := db.ListTodos("anytime")
	for _, id := range []string{"any1", "any2"} {
		if !slices.Contains(idsOf(anytime), id) {
			t.Errorf("anytime lacks %s: %v", id, idsOf(anytime))
		}
	}
	for _, view := range []string{"inbox", "today", "upcoming", "anytime", "someday"} {
		got, _ := db.ListTodos(view)
		if slices.Contains(idsOf(got), "hidden") || slices.Contains(idsOf(got), "binned") {
			t.Errorf("%s lists a todo in the Trash: %v", view, idsOf(got))
		}
	}
}

func TestIncludeCompletedUsesTheLogCutoff(t *testing.T) {
	db := fixture(t)
	got, err := db.Todos(TodoQuery{Project: "proj", IncludeCompleted: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"any1", "done1", "any2"}; !slices.Equal(idsOf(got), want) {
		t.Errorf("project with completed = %v, want %v", idsOf(got), want)
	}
}

func TestProjectAreaAndTagLists(t *testing.T) {
	db := fixture(t)
	cases := []struct {
		q    TodoQuery
		want []string
	}{
		{TodoQuery{Project: "proj"}, []string{"any1", "any2"}}, // root todos, then each heading
		{TodoQuery{Area: "area"}, nil},                         // only todos filed in the area itself
		{TodoQuery{TagID: "work"}, []string{"any2", "any1"}},
		{TodoQuery{Project: "proj", TagID: "ready"}, []string{"any1"}},
	}
	for _, c := range cases {
		got, err := db.Todos(c.q)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(idsOf(got), c.want) {
			t.Errorf("%+v = %v, want %v", c.q, idsOf(got), c.want)
		}
		for _, td := range got {
			if td.ID == "any1" && !sameSet(splitList(td.TagNames), []string{"Ready", "Work"}) {
				t.Errorf("%+v: any1 tags %q, want both", c.q, td.TagNames)
			}
		}
	}
}

func TestListLogbookRangeAndLimit(t *testing.T) {
	db := fixture(t)
	all, err := db.ListLogbook(LogbookOptions{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"done1", "done2", "done3"}; !slices.Equal(idsOf(all), want) {
		t.Errorf("logbook = %v, want %v", idsOf(all), want)
	}
	from, to, _ := ParseLogbookRange(time.Now().AddDate(0, 0, -5).Format("2006-01-02"), time.Now().Format("2006-01-02"), time.Now(), time.Monday)
	ranged, _ := db.ListLogbook(LogbookOptions{Limit: -1, Since: from, Until: to})
	if want := []string{"done1", "done2"}; !slices.Equal(idsOf(ranged), want) {
		t.Errorf("logbook range = %v, want %v", idsOf(ranged), want)
	}
	limited, _ := db.ListLogbook(LogbookOptions{Limit: 1, Offset: 1})
	if want := []string{"done2"}; !slices.Equal(idsOf(limited), want) {
		t.Errorf("limit 1 offset 1 = %v", idsOf(limited))
	}
}

func TestGetTodo(t *testing.T) {
	db := fixture(t)
	byID, err := db.GetTodo("any1")
	if err != nil || byID.Name != "Anytime one" || len(byID.ChecklistItems) != 1 || byID.ProjectName != "Kitchen" {
		t.Errorf("by id = %+v, %v", byID, err)
	}
	byTitle, err := db.GetTodo("Anytime two")
	if err != nil || byTitle.ID != "any2" || byTitle.HeadingName != "Tiles" || byTitle.ProjectName != "Kitchen" {
		t.Errorf("by title = %+v, %v", byTitle, err)
	}
	if _, err := db.GetTodo("Same"); err == nil {
		t.Error("an ambiguous title should fail")
	}
	if _, err := db.GetTodo("binned"); err == nil {
		t.Error("a trashed todo shouldn't be found")
	}
}

func TestRepeatingViews(t *testing.T) {
	f := thingstest.New(t)
	f.Task(thingstest.Task{UUID: "tmpl", Title: "Weekly review", Start: 2, Repeating: true, NextInstanceStartDate: thingstest.Days(1),
		Deadline: thingstest.Date(time.Date(4001, 1, 1, 0, 0, 0, 0, time.Local)), TodayIndexReferenceDate: thingstest.Days(1)})
	f.Task(thingstest.Task{UUID: "paused", Title: "Paused", Start: 2, Repeating: true, Paused: true})
	f.Task(thingstest.Task{UUID: "inst", Title: "Weekly review", Start: 1, StartDate: thingstest.Days(0), RepeatingTemplate: "tmpl"})
	f.Task(thingstest.Task{UUID: "tm", Title: "Dentist", Start: 1, StartDate: thingstest.Days(1)})
	f.Task(thingstest.Task{UUID: "due", Title: "Taxes", Start: 1, Deadline: thingstest.Days(5)})
	f.Task(thingstest.Task{UUID: "proj", Title: "Move", Type: thingstest.Project, Start: 1, Deadline: thingstest.Days(2)})
	db := openFixture(t, f)

	tomorrow, _ := db.ListTodos("tomorrow")
	if got := idsOf(tomorrow); !slices.Contains(got, "tmpl") || !slices.Contains(got, "tm") || len(got) != 2 {
		t.Errorf("tomorrow = %v", got)
	}
	for _, td := range tomorrow {
		if td.ID == "tmpl" && (!td.Repeating || td.DueDate != nil || td.ActivationDate == nil) {
			t.Errorf("template = %+v", td)
		}
	}
	deadlines, _ := db.ListTodos("deadlines")
	if got := idsOf(deadlines); !slices.Equal(got, []string{"proj", "due"}) {
		t.Errorf("deadlines = %v", got)
	}
	repeating, _ := db.ListTodos("repeating")
	if got := idsOf(repeating); !slices.Equal(got, []string{"tmpl", "paused"}) || !repeating[1].Paused {
		t.Errorf("repeating = %v %+v", got, repeating)
	}
	inst, _ := db.GetTodo("inst")
	if inst.RepeatingTemplateID != "tmpl" || inst.Repeats != "instance" {
		t.Errorf("instance = %+v", inst)
	}
	tmpl, _ := db.GetTodo("tmpl")
	doc := TodoToMarkdown(tmpl)
	if !strings.Contains(doc, "when: "+tmpl.ActivationDate.Format("2006-01-02")+"\n") || !strings.Contains(doc, "deadline: \n") {
		t.Errorf("template document:\n%s", doc)
	}
	if _, _, err := DiffTodo(tmpl, strings.Replace(doc, "deadline: \n", "deadline: 2027-01-01\n", 1)); err == nil {
		t.Error("changing a template's deadline should fail")
	}
	if c, _, err := DiffTodo(tmpl, doc); err != nil || !c.Empty() {
		t.Errorf("unedited template = %+v, %v", c, err)
	}
}

func TestAnytimeAndSomedayFollowTheSidebar(t *testing.T) {
	f := thingstest.New(t)
	f.Area("a1", "Home", 0)
	f.Task(thingstest.Task{UUID: "p1", Title: "Kitchen", Type: thingstest.Project, Area: "a1", Start: 1, Index: 1})
	f.Task(thingstest.Task{UUID: "p0", Title: "No area", Type: thingstest.Project, Start: 1, Index: 2})
	f.Task(thingstest.Task{UUID: "sp", Title: "Dream", Type: thingstest.Project, Start: 2})
	f.Task(thingstest.Task{UUID: "inArea", Title: "Area todo", Area: "a1", Start: 1, Index: 0})
	f.Task(thingstest.Task{UUID: "inP1", Title: "Kitchen todo", Project: "p1", Start: 1, Index: 0})
	f.Task(thingstest.Task{UUID: "inP0", Title: "Project todo", Project: "p0", Start: 1, Index: 0})
	f.Task(thingstest.Task{UUID: "loose", Title: "Loose", Start: 1, Index: 9})
	f.Task(thingstest.Task{UUID: "inSomeday", Title: "In a Someday project", Project: "sp", Start: 1})
	db := openFixture(t, f)

	anytime, _ := db.ListTodos("anytime")
	if got, want := idsOf(anytime), []string{"loose", "inP0", "inArea", "inP1"}; !slices.Equal(got, want) {
		t.Errorf("anytime = %v, want %v", got, want)
	}
	for _, td := range anytime {
		if td.ID == "inP1" && td.AreaName != "Home" {
			t.Errorf("a project todo should carry the project's area: %+v", td)
		}
	}
	someday, _ := db.ListTodos("someday")
	if got := idsOf(someday); !slices.Equal(got, []string{"sp"}) || !someday[0].IsProject {
		t.Errorf("someday = %v", got)
	}
}
