//go:build integration

package things

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// These tests compare DB reads against JXA reads to ensure the DB queries
// produce the same results as the Things GUI. JXA is the ground truth.
//
// Run with: go test -tags=integration -v ./internal/things/

func TestMain(m *testing.M) {
	// Quick check that Things is running and JXA works
	_, err := RunJXA(`Application("Things3").name()`)
	if err != nil {
		fmt.Fprintf(os.Stderr, "SKIP: Things 3 not available: %v\n", err)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestTodayMatchesGUI(t *testing.T) {
	compareView(t, "Today", func(db *DB) ([]Todo, error) {
		return db.ListTodos("today")
	})
}

func TestInboxMatchesGUI(t *testing.T) {
	compareView(t, "Inbox", func(db *DB) ([]Todo, error) {
		return db.ListTodos("inbox")
	})
}

func TestUpcomingMatchesGUI(t *testing.T) {
	compareView(t, "Upcoming", func(db *DB) ([]Todo, error) {
		return db.ListTodos("upcoming")
	})
}

func TestAnytimeMatchesGUI(t *testing.T) {
	compareView(t, "Anytime", func(db *DB) ([]Todo, error) {
		return db.ListTodos("anytime")
	})
}

func TestSomedayMatchesGUI(t *testing.T) {
	compareView(t, "Someday", func(db *DB) ([]Todo, error) {
		return db.ListTodos("someday")
	})
}

func TestLogbookMatchesGUI(t *testing.T) {
	// Logbook can be very large; JXA times out enumerating all items.
	// Verify DB returns completed/canceled items sorted by stopDate DESC.
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	dbTodos, err := db.ListLogbook(LogbookOptions{})
	if err != nil {
		t.Fatalf("db logbook: %v", err)
	}

	if len(dbTodos) == 0 {
		t.Skip("Logbook is empty")
	}

	// Verify all items are completed or canceled
	for _, todo := range dbTodos {
		if todo.Status != StatusCompleted && todo.Status != StatusCanceled {
			t.Errorf("logbook item %q (%s) has status %s, expected completed or canceled",
				todo.Name, todo.ID, todo.Status)
		}
	}

	// Verify sorted by completion/cancellation date descending
	for i := 1; i < len(dbTodos); i++ {
		prev := completionTime(dbTodos[i-1])
		curr := completionTime(dbTodos[i])
		if prev != nil && curr != nil && curr.After(*prev) {
			t.Errorf("logbook not sorted: item %d (%s) is newer than item %d (%s)",
				i, dbTodos[i].Name, i-1, dbTodos[i-1].Name)
			break
		}
	}

	t.Logf("logbook: %d items, all completed/canceled, sorted by date", len(dbTodos))
}

func completionTime(todo Todo) *time.Time {
	if todo.CompletionDate != nil {
		return todo.CompletionDate
	}
	return todo.CancellationDate
}

func TestProjectListMatchesGUI(t *testing.T) {
	jxaRaw, err := RunJXA(listProjectsScript)
	if err != nil {
		t.Fatalf("jxa projects: %v", err)
	}
	var allJXAProjects []Project
	if err := json.Unmarshal(jxaRaw, &allJXAProjects); err != nil {
		t.Fatalf("parse jxa projects: %v", err)
	}
	// JXA also returns projects completed or canceled since the last log;
	// ListProjects returns open projects only.
	var jxaProjects []Project
	for _, p := range allJXAProjects {
		if p.Status == StatusOpen {
			jxaProjects = append(jxaProjects, p)
		}
	}

	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	dbProjects, err := db.ListProjects()
	if err != nil {
		t.Fatalf("db projects: %v", err)
	}

	if len(dbProjects) != len(jxaProjects) {
		t.Errorf("count mismatch: db=%d jxa=%d", len(dbProjects), len(jxaProjects))
	}

	jxaByID := make(map[string]Project, len(jxaProjects))
	for _, p := range jxaProjects {
		jxaByID[p.ID] = p
	}

	for _, dbP := range dbProjects {
		jxaP, ok := jxaByID[dbP.ID]
		if !ok {
			t.Errorf("DB project %q (%s) not in JXA", dbP.Name, dbP.ID)
			continue
		}
		if dbP.Name != jxaP.Name {
			t.Errorf("project %s name: db=%q jxa=%q", dbP.ID, dbP.Name, jxaP.Name)
		}
	}
}

func TestTrashMatchesGUI(t *testing.T) {
	// DB caps trash at 50; verify the DB items are all present in JXA's Trash.
	jxaIDs := jxaListIDs(t, "Trash")
	jxaSet := make(map[string]bool, len(jxaIDs))
	for _, id := range jxaIDs {
		jxaSet[id] = true
	}

	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	dbTodos, err := db.ListTodos("trash")
	if err != nil {
		t.Fatalf("db trash: %v", err)
	}
	if len(dbTodos) == 0 {
		t.Skip("Trash is empty")
	}

	for _, todo := range dbTodos {
		if !jxaSet[todo.ID] {
			t.Errorf("DB trash item %q (%s) not found in JXA Trash", todo.Name, todo.ID)
		}
	}
	t.Logf("trash: %d DB items (limit 50) out of %d JXA items", len(dbTodos), len(jxaIDs))
}

// TestViewsSkipTodosInTrashedContainers checks that todos inside a trashed
// project or heading, which keep trashed = 0 themselves, stay out of every
// view, as they do in the Things GUI.
func TestViewsSkipTodosInTrashedContainers(t *testing.T) {
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	rows, err := db.db.Query(`SELECT t.uuid FROM TMTask t
		LEFT JOIN TMTask p ON t.project = p.uuid
		LEFT JOIN TMTask h ON t.heading = h.uuid
		LEFT JOIN TMTask hp ON h.project = hp.uuid
		WHERE t.type = 0 AND t.trashed = 0
		  AND (p.trashed = 1 OR h.trashed = 1 OR hp.trashed = 1)`)
	if err != nil {
		t.Fatal(err)
	}
	hidden := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		hidden[id] = true
	}
	rows.Close()
	if len(hidden) == 0 {
		t.Skip("no todos inside a trashed project or heading")
	}

	logbook, err := db.ListLogbook(LogbookOptions{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	for _, td := range logbook {
		if hidden[td.ID] {
			t.Errorf("logbook lists %s, inside a trashed project or heading", td.ID)
		}
	}
	for _, view := range []string{"inbox", "today", "upcoming", "anytime", "someday", "trash"} {
		todos, err := db.ListTodos(view)
		if err != nil {
			t.Fatalf("%s: %v", view, err)
		}
		for _, todo := range todos {
			if hidden[todo.ID] {
				t.Errorf("%s lists %q (%s), which is inside a trashed project or heading", view, todo.Name, todo.ID)
			}
		}
	}
}

func TestTomorrowMatchesGUI(t *testing.T) {
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	todos, err := db.ListTodos("tomorrow")
	if err != nil {
		t.Fatalf("db tomorrow: %v", err)
	}
	raw, err := RunJXA(`JSON.stringify(Application("Things3").lists.byName("Tomorrow").toDos.id())`)
	if err != nil {
		t.Fatalf("jxa tomorrow: %v", err)
	}
	var jxaIDs []string
	if err := json.Unmarshal(raw, &jxaIDs); err != nil {
		t.Fatal(err)
	}
	var dbIDs []string
	for _, td := range todos {
		dbIDs = append(dbIDs, td.ID)
	}
	if strings.Join(dbIDs, ",") != strings.Join(jxaIDs, ",") {
		t.Errorf("tomorrow differs:\n db  %v\n jxa %v", dbIDs, jxaIDs)
	}
}

func TestTodayMorningSubsetOfToday(t *testing.T) {
	// JXA has no startBucket concept; verify morning items appear in today and have bucket=0.
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	morning, err := db.ListTodos("today-morning")
	if err != nil {
		t.Fatalf("db today-morning: %v", err)
	}
	if len(morning) == 0 {
		t.Skip("no today-morning todos")
	}

	allToday, err := db.ListTodos("today")
	if err != nil {
		t.Fatalf("db today: %v", err)
	}
	todaySet := make(map[string]bool, len(allToday))
	for _, td := range allToday {
		todaySet[td.ID] = true
	}

	for _, todo := range morning {
		if !todaySet[todo.ID] {
			t.Errorf("today-morning todo %q (%s) not in today", todo.Name, todo.ID)
		}
		if todo.StartBucket != 0 {
			t.Errorf("today-morning todo %q has startBucket %d, want 0", todo.Name, todo.StartBucket)
		}
	}
	t.Logf("today-morning: %d todos", len(morning))
}

func TestTodayEveningSubsetOfToday(t *testing.T) {
	// JXA has no startBucket concept; verify evening items appear in today and have bucket=1.
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	evening, err := db.ListTodos("today-evening")
	if err != nil {
		t.Fatalf("db today-evening: %v", err)
	}
	if len(evening) == 0 {
		t.Skip("no today-evening todos")
	}

	allToday, err := db.ListTodos("today")
	if err != nil {
		t.Fatalf("db today: %v", err)
	}
	todaySet := make(map[string]bool, len(allToday))
	for _, td := range allToday {
		todaySet[td.ID] = true
	}

	for _, todo := range evening {
		if !todaySet[todo.ID] {
			t.Errorf("today-evening todo %q (%s) not in today", todo.Name, todo.ID)
		}
		if todo.StartBucket != 1 {
			t.Errorf("today-evening todo %q has startBucket %d, want 1", todo.Name, todo.StartBucket)
		}
	}
	t.Logf("today-evening: %d todos", len(evening))
}

func TestGetTodoMatchesGUI(t *testing.T) {
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	// Find a stable todo to compare — inbox first, fall back to today.
	todos, err := db.ListTodos("inbox")
	if err != nil || len(todos) == 0 {
		todos, err = db.ListTodos("today")
		if err != nil || len(todos) == 0 {
			t.Skip("no todos available to test GetTodo")
		}
	}

	id := todos[0].ID
	dbTodo, err := db.GetTodo(id)
	if err != nil {
		t.Fatalf("db GetTodo %s: %v", id, err)
	}
	jxaTodo, err := GetTodo(id)
	if err != nil {
		t.Fatalf("jxa GetTodo %s: %v", id, err)
	}

	if dbTodo.Name != jxaTodo.Name {
		t.Errorf("name: db=%q jxa=%q", dbTodo.Name, jxaTodo.Name)
	}
	if dbTodo.Status != jxaTodo.Status {
		t.Errorf("status: db=%q jxa=%q", dbTodo.Status, jxaTodo.Status)
	}
	if dbTodo.Notes != jxaTodo.Notes {
		t.Errorf("notes: db=%q jxa=%q", dbTodo.Notes, jxaTodo.Notes)
	}
	if dbTodo.TagNames != jxaTodo.TagNames {
		t.Errorf("tagNames: db=%q jxa=%q", dbTodo.TagNames, jxaTodo.TagNames)
	}
	t.Logf("GetTodo %s: %q (status=%s)", id, dbTodo.Name, dbTodo.Status)
}

func TestGetProjectMatchesGUI(t *testing.T) {
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	projects, err := db.ListProjects()
	if err != nil {
		t.Fatalf("db ListProjects: %v", err)
	}
	if len(projects) == 0 {
		t.Skip("no open projects")
	}

	id := projects[0].ID
	dbProject, err := db.GetProject(id)
	if err != nil {
		t.Fatalf("db GetProject %s: %v", id, err)
	}
	jxaProject, err := GetProject(id)
	if err != nil {
		t.Fatalf("jxa GetProject %s: %v", id, err)
	}

	if dbProject.Name != jxaProject.Name {
		t.Errorf("name: db=%q jxa=%q", dbProject.Name, jxaProject.Name)
	}
	if dbProject.Status != jxaProject.Status {
		t.Errorf("status: db=%q jxa=%q", dbProject.Status, jxaProject.Status)
	}
	if dbProject.Notes != jxaProject.Notes {
		t.Errorf("notes: db=%q jxa=%q", dbProject.Notes, jxaProject.Notes)
	}
	t.Logf("GetProject %s: %q", id, dbProject.Name)
}

func TestProjectTodosMatchGUI(t *testing.T) {
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	projects, err := db.ListProjects()
	if err != nil {
		t.Fatalf("db ListProjects: %v", err)
	}

	// Find first project that has todos.
	var name string
	var dbTodos []Todo
	for _, p := range projects {
		todos, err := db.Todos(TodoQuery{Project: p.ID})
		if err != nil || len(todos) == 0 {
			continue
		}
		name, dbTodos = p.Name, todos
		break
	}
	if name == "" {
		t.Skip("no projects with open todos")
	}

	jxaTodos, err := ListProjectTodos(name)
	if err != nil {
		t.Fatalf("jxa ListProjectTodos %q: %v", name, err)
	}

	dbIDs := make([]string, len(dbTodos))
	for i, td := range dbTodos {
		dbIDs[i] = td.ID
	}
	// JXA's project.toDos() includes finished todos; the list is open ones.
	var jxaIDs []string
	for _, td := range jxaTodos {
		if td.Status == StatusOpen {
			jxaIDs = append(jxaIDs, td.ID)
		}
	}
	if strings.Join(dbIDs, ",") != strings.Join(jxaIDs, ",") {
		t.Errorf("project %q order differs:\n db  %v\n jxa %v", name, dbIDs, jxaIDs)
	}

	onlyJXA, onlyDB, _ := setDiff(jxaIDs, dbIDs)
	if len(onlyJXA) > 0 || len(onlyDB) > 0 {
		t.Errorf("project %q todo mismatch: db=%d jxa=%d", name, len(dbIDs), len(jxaIDs))
		for _, id := range onlyJXA {
			t.Logf("  in JXA only: %s", id)
		}
		for _, id := range onlyDB {
			t.Logf("  in DB only: %s", id)
		}
	}
	t.Logf("project %q: %d todos", name, len(dbTodos))
}

func TestAreaTodosMatchGUI(t *testing.T) {
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	areas, err := db.ListAreas()
	if err != nil {
		t.Fatalf("db ListAreas: %v", err)
	}

	// Find first area that has todos.
	var name string
	var dbTodos []Todo
	for _, a := range areas {
		todos, err := db.Todos(TodoQuery{Area: a.ID})
		if err != nil || len(todos) == 0 {
			continue
		}
		name, dbTodos = a.Name, todos
		break
	}
	if name == "" {
		t.Skip("no areas with open todos")
	}

	jxaTodos, err := ListAreaTodos(name)
	if err != nil {
		t.Fatalf("jxa ListAreaTodos %q: %v", name, err)
	}

	dbIDs := make([]string, len(dbTodos))
	for i, td := range dbTodos {
		dbIDs[i] = td.ID
	}
	// JXA's area.toDos() also has finished todos; compare open ones, in order.
	var jxaIDs []string
	for _, td := range jxaTodos {
		if td.Status == StatusOpen {
			jxaIDs = append(jxaIDs, td.ID)
		}
	}
	if strings.Join(dbIDs, ",") != strings.Join(jxaIDs, ",") {
		t.Errorf("area %q order differs:\n db  %v\n jxa %v", name, dbIDs, jxaIDs)
	}

	onlyJXA, onlyDB, _ := setDiff(jxaIDs, dbIDs)
	if len(onlyJXA) > 0 || len(onlyDB) > 0 {
		t.Errorf("area %q todo mismatch: db=%d jxa=%d", name, len(dbIDs), len(jxaIDs))
		for _, id := range onlyJXA {
			t.Logf("  in JXA only: %s", id)
		}
		for _, id := range onlyDB {
			t.Logf("  in DB only: %s", id)
		}
	}
	t.Logf("area %q: %d todos", name, len(dbTodos))
}

func TestTagTodosMatchGUI(t *testing.T) {
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	tags, err := db.ListTags()
	if err != nil {
		t.Fatalf("db ListTags: %v", err)
	}

	// Find first tag that has open todos.
	var name string
	var dbTodos []Todo
	for _, tag := range tags {
		todos, err := db.Todos(TodoQuery{TagID: tag.ID})
		if err != nil || len(todos) == 0 {
			continue
		}
		name, dbTodos = tag.Name, todos
		break
	}
	if name == "" {
		t.Skip("no tags with open todos")
	}

	jxaTodos, err := ListTagTodos(name)
	if err != nil {
		t.Fatalf("jxa ListTagTodos %q: %v", name, err)
	}

	dbIDs := make([]string, len(dbTodos))
	for i, td := range dbTodos {
		dbIDs[i] = td.ID
	}
	jxaIDs := make([]string, len(jxaTodos))
	for i, td := range jxaTodos {
		jxaIDs[i] = td.ID
	}

	onlyJXA, onlyDB, _ := setDiff(jxaIDs, dbIDs)
	if len(onlyJXA) > 0 || len(onlyDB) > 0 {
		t.Errorf("tag %q todo mismatch: db=%d jxa=%d", name, len(dbIDs), len(jxaIDs))
		for _, id := range onlyJXA {
			t.Logf("  in JXA only: %s", id)
		}
		for _, id := range onlyDB {
			t.Logf("  in DB only: %s", id)
		}
	}
	t.Logf("tag %q: %d todos", name, len(dbTodos))
}

func TestTagListMatchesGUI(t *testing.T) {
	jxaRaw, err := RunJXA(listTagsScript)
	if err != nil {
		t.Fatalf("jxa tags: %v", err)
	}
	var jxaTags []Tag
	if err := json.Unmarshal(jxaRaw, &jxaTags); err != nil {
		t.Fatalf("parse jxa tags: %v", err)
	}

	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	dbTags, err := db.ListTags()
	if err != nil {
		t.Fatalf("db tags: %v", err)
	}

	if len(dbTags) != len(jxaTags) {
		t.Errorf("count mismatch: db=%d jxa=%d", len(dbTags), len(jxaTags))
	}

	jxaByID := make(map[string]Tag, len(jxaTags))
	for _, tg := range jxaTags {
		jxaByID[tg.ID] = tg
	}

	for _, dbT := range dbTags {
		jxaT, ok := jxaByID[dbT.ID]
		if !ok {
			t.Errorf("DB tag %q (%s) not in JXA", dbT.Name, dbT.ID)
			continue
		}
		if dbT.Name != jxaT.Name {
			t.Errorf("tag %s name: db=%q jxa=%q", dbT.ID, dbT.Name, jxaT.Name)
		}
	}
}

// TestAnytimeOrderMatchesGUI compares Anytime's open todos with JXA's, in
// order: loose first, then each project and area in sidebar order.
func TestAnytimeOrderMatchesGUI(t *testing.T) {
	db, err := OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	todos, err := db.ListTodos("anytime")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := RunJXA(`JSON.stringify(Application("Things3").lists.byName("Anytime").toDos().filter(t => t.status() === "open").map(t => t.id()))`)
	if err != nil {
		t.Fatalf("jxa anytime: %v", err)
	}
	var jxaIDs []string
	if err := json.Unmarshal(raw, &jxaIDs); err != nil {
		t.Fatal(err)
	}
	var dbIDs []string
	for _, td := range todos {
		dbIDs = append(dbIDs, td.ID)
	}
	if strings.Join(dbIDs, ",") != strings.Join(jxaIDs, ",") {
		t.Errorf("anytime order differs:\n db  %v\n jxa %v", dbIDs, jxaIDs)
	}
}
