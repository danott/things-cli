// Package thingstest builds a Things database for tests, from the real
// schema, so queries and commands can be tested without Things.
//
// testdata/schema.sql is the live schema (databaseVersion 29) without the
// sqlite_sequence line. To regenerate it:
//
//	sqlite3 -readonly "file:$DB?mode=ro" .schema | grep -v sqlite_sequence > testdata/schema.sql
//
// Rows need Things' non-null values (an empty string for notes, 0 for
// indexes); the helpers fill them in. Views read the clock, so seed dates
// relative to today with Date.
package thingstest

import (
	"database/sql"
	_ "embed"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed testdata/schema.sql
var schema string

// DB is a fixture database. Path is what things.OpenDBAt opens.
type DB struct {
	Path string
	db   *sql.DB
	t    testing.TB
}

// New creates an empty database with the real schema and a TMSettings row
// whose log cutoff is the Unix epoch, so nothing finished counts as logged
// until Settings says otherwise.
func New(t testing.TB) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main.sqlite")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("load schema: %v", err)
	}
	d := &DB{Path: path, db: db, t: t}
	d.exec(`INSERT INTO TMSettings (uuid, logInterval, manualLogDate, groupTodayByParent) VALUES ('settings', 0, 0, 0)`)
	return d
}

func (d *DB) exec(query string, args ...any) {
	d.t.Helper()
	if _, err := d.db.Exec(query, args...); err != nil {
		d.t.Fatalf("%s: %v", query, err)
	}
}

// Date packs a day the way Things stores startDate and deadline.
func Date(t time.Time) int64 {
	return (int64(t.Year()) << 16) + (int64(t.Month()) << 12) + (int64(t.Day()) << 7)
}

// Days is Date for today plus n days.
func Days(n int) int64 { return Date(time.Now().AddDate(0, 0, n)) }

// Kinds of TMTask rows.
const (
	Todo    = 0
	Project = 1
	Heading = 2
)

// Statuses of TMTask rows.
const (
	Open      = 0
	Canceled  = 2
	Completed = 3
)

// Task is a TMTask row; zero values are Things' defaults.
type Task struct {
	UUID, Title, Notes      string
	Type, Status, Start     int // Start: 0 Inbox, 1 Anytime, 2 Someday
	StartDate, Deadline     int64
	StartBucket             int // 1 This Evening
	Index, TodayIndex       int
	Project, Area, Heading  string
	Trashed                 bool
	Stop, Created           time.Time
	Repeating               bool   // a repeat template
	RepeatingTemplate       string // an instance of this template
	ReminderTime            int64
	TodayIndexReferenceDate int64
	NextInstanceStartDate   int64 // a template's next date
	Paused                  bool  // a paused template
}

// Task inserts a row.
func (d *DB) Task(t Task) {
	d.t.Helper()
	nullInt := func(v int64) any {
		if v == 0 {
			return nil
		}
		return v
	}
	nullStr := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	var stop any
	if !t.Stop.IsZero() {
		stop = float64(t.Stop.UnixNano()) / 1e9
	}
	created := t.Created
	if created.IsZero() {
		created = time.Now()
	}
	var rule any
	if t.Repeating {
		rule = []byte("rule")
	}
	paused := 0
	if t.Paused {
		paused = 1
	}
	trashed := 0
	if t.Trashed {
		trashed = 1
	}
	d.exec(`INSERT INTO TMTask (uuid, title, notes, type, status, start, startDate, deadline, startBucket,
		"index", todayIndex, project, area, heading, trashed, stopDate, creationDate, userModificationDate,
		rt1_recurrenceRule, rt1_repeatingTemplate, reminderTime, todayIndexReferenceDate,
		rt1_nextInstanceStartDate, rt1_instanceCreationPaused, leavesTombstone)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		t.UUID, t.Title, t.Notes, t.Type, t.Status, t.Start, nullInt(t.StartDate), nullInt(t.Deadline), t.StartBucket,
		t.Index, t.TodayIndex, nullStr(t.Project), nullStr(t.Area), nullStr(t.Heading), trashed, stop,
		float64(created.Unix()), float64(created.Unix()), rule, nullStr(t.RepeatingTemplate), nullInt(t.ReminderTime),
		nullInt(t.TodayIndexReferenceDate), nullInt(t.NextInstanceStartDate), paused)
}

// Area inserts an area.
func (d *DB) Area(uuid, title string, index int) {
	d.exec(`INSERT INTO TMArea (uuid, title, visible, "index") VALUES (?, ?, 1, ?)`, uuid, title, index)
}

// Tag inserts a tag; parent may be "".
func (d *DB) Tag(uuid, title, parent string) {
	var p any
	if parent != "" {
		p = parent
	}
	d.exec(`INSERT INTO TMTag (uuid, title, parent, "index") VALUES (?, ?, ?, 0)`, uuid, title, p)
}

// TaskTag tags a task.
func (d *DB) TaskTag(task, tag string) {
	d.exec(`INSERT INTO TMTaskTag (tasks, tags) VALUES (?, ?)`, task, tag)
}

// ChecklistItem adds an item to a todo.
func (d *DB) ChecklistItem(uuid, task, title string, status, index int) {
	d.exec(`INSERT INTO TMChecklistItem (uuid, title, status, "index", task) VALUES (?, ?, ?, ?, ?)`,
		uuid, title, status, index, task)
}

// LogCutoff sets TMSettings.manualLogDate: items finished at or before it
// are in the Logbook; later ones still show in their lists.
func (d *DB) LogCutoff(t time.Time) {
	d.exec(`UPDATE TMSettings SET manualLogDate = ?`, float64(t.Unix()))
}

// AuthToken sets the URL scheme token Things keeps.
func (d *DB) AuthToken(token string) {
	d.exec(`UPDATE TMSettings SET uriSchemeAuthenticationToken = ?`, token)
}
