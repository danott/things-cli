package things

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
)

// miniDB is a database with just the tables and columns the todo queries
// read, enough to test them without Things.
func miniDB(t *testing.T, stmts ...string) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main.sqlite")
	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	schema := []string{
		`CREATE TABLE TMTask (uuid TEXT PRIMARY KEY, title TEXT, status INTEGER DEFAULT 0, notes TEXT DEFAULT '',
			startDate INTEGER, deadline INTEGER, creationDate REAL, userModificationDate REAL, stopDate REAL,
			todayIndex INTEGER DEFAULT 0, startBucket INTEGER DEFAULT 0, project TEXT, area TEXT, heading TEXT,
			type INTEGER DEFAULT 0, trashed INTEGER DEFAULT 0, start INTEGER DEFAULT 1, reminderTime INTEGER,
			"index" INTEGER DEFAULT 0, todayIndexReferenceDate INTEGER, rt1_instanceCreationStartDate INTEGER,
			rt1_recurrenceRule BLOB, rt1_repeatingTemplate TEXT)`,
		`CREATE TABLE TMArea (uuid TEXT PRIMARY KEY, title TEXT, "index" INTEGER DEFAULT 0)`,
		`CREATE TABLE TMTag (uuid TEXT PRIMARY KEY, title TEXT, parent TEXT, "index" INTEGER DEFAULT 0)`,
		`CREATE TABLE TMTaskTag (tasks TEXT, tags TEXT)`,
		`CREATE TABLE TMAreaTag (areas TEXT, tags TEXT)`,
		`CREATE TABLE TMChecklistItem (uuid TEXT, title TEXT, status INTEGER, task TEXT, "index" INTEGER)`,
		`CREATE TABLE TMSettings (uuid TEXT, manualLogDate REAL, uriSchemeAuthenticationToken TEXT)`,
	}
	for _, s := range append(schema, stmts...) {
		if _, err := raw.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	raw.Close()
	db, err := openDBAt(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func ids(todos []Todo) []string {
	var out []string
	for _, t := range todos {
		out = append(out, t.ID)
	}
	slices.Sort(out)
	return out
}

func TestTodosTagFilterKeepsEveryTag(t *testing.T) {
	db := miniDB(t,
		`INSERT INTO TMSettings VALUES ('s', 1000, NULL)`,
		`INSERT INTO TMTag (uuid, title) VALUES ('ready', 'Ready'), ('work', 'Work')`,
		`INSERT INTO TMTask (uuid, title, type) VALUES ('p', 'Proj', 1)`,
		`INSERT INTO TMTask (uuid, title, project) VALUES ('t1', 'Both tags', 'p'), ('t2', 'Work only', 'p'), ('t3', 'Elsewhere', NULL)`,
		`INSERT INTO TMTask (uuid, title, project, status, stopDate) VALUES ('done-late', 'Unlogged', 'p', 3, 2000), ('done-early', 'Logged', 'p', 3, 500)`,
		`INSERT INTO TMTaskTag VALUES ('t1', 'ready'), ('t1', 'work'), ('t2', 'work'), ('t3', 'ready'), ('done-late', 'ready'), ('done-early', 'ready')`,
	)
	cases := []struct {
		q    TodoQuery
		want []string
	}{
		{TodoQuery{TagID: "ready"}, []string{"t1", "t3"}},
		{TodoQuery{Project: "p", TagID: "ready"}, []string{"t1"}},
		{TodoQuery{Project: "p"}, []string{"t1", "t2"}},
		{TodoQuery{Project: "p", TagID: "ready", IncludeCompleted: true}, []string{"done-late", "t1"}},
	}
	for _, c := range cases {
		got, err := db.Todos(c.q)
		if err != nil {
			t.Fatalf("%+v: %v", c.q, err)
		}
		if !slices.Equal(ids(got), c.want) {
			t.Errorf("%+v = %v, want %v", c.q, ids(got), c.want)
		}
		for _, td := range got {
			if td.ID == "t1" && !sameSet(splitList(td.TagNames), []string{"Ready", "Work"}) {
				t.Errorf("%+v: t1 has tags %q, want both", c.q, td.TagNames)
			}
		}
	}
	// By name, through the resolver, as the CLI and MCP do.
	tag, err := db.ResolveTag("Ready")
	if err != nil || tag.ID != "ready" {
		t.Fatalf("ResolveTag = %v, %v", tag, err)
	}
	if err := (TodoQuery{Project: "p", Area: "a"}).Validate(); err == nil {
		t.Error("project and area together should fail")
	}
}
