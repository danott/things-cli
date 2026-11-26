package things

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const defaultDBDir = "Library/Group Containers/JLMPQHK86H.com.culturedcode.ThingsMac"

// DB provides read-only access to the Things SQLite database.
type DB struct {
	db *sql.DB
}

// OpenDB opens the Things database in read-only mode.
func OpenDB() (*DB, error) {
	path, err := FindDBPath()
	if err != nil {
		return nil, err
	}
	return openDBAt(path)
}

// openDBAt opens the database at path, read-only.
func openDBAt(path string) (*DB, error) {
	db, err := sql.Open("sqlite3", fmt.Sprintf("file:%s?mode=ro", path))
	if err != nil {
		return nil, fmt.Errorf("open things db: %w", err)
	}
	// Verify we can read
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("things db ping: %w", err)
	}
	return &DB{db: db}, nil
}

func (d *DB) Close() error {
	return d.db.Close()
}

func FindDBPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	containerDir := filepath.Join(home, defaultDBDir)

	// Use glob instead of ReadDir — ReadDir is ~1.5s on Group Containers, glob is ~2ms
	pattern := filepath.Join(containerDir, "ThingsData-*", "Things Database.thingsdatabase", "main.sqlite")
	matches, err := filepath.Glob(pattern)
	if err == nil && len(matches) > 0 {
		return matches[0], nil
	}

	// Fallback: old location (pre-2023)
	oldPath := filepath.Join(containerDir, "Things Database.thingsdatabase", "main.sqlite")
	if _, err := os.Stat(oldPath); err == nil {
		return oldPath, nil
	}

	// Glob swallows I/O errors, so check whether macOS's privacy protection
	// is blocking the container before reporting it missing. Opening the
	// directory without reading it is cheap.
	if f, err := os.Open(containerDir); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return "", fmt.Errorf("macOS denied access to %s: allow the app running things to access data from other apps (System Settings → Privacy & Security → Files & Folders), then restart it", containerDir)
		}
	} else {
		f.Close()
	}
	return "", fmt.Errorf("Things database not found in %s", containerDir)
}

// Things date encoding: (year << 16) + (month << 12) + (day << 7)
func decodeThingsDate(encoded int64) time.Time {
	day := int((encoded >> 7) & 0x1F)
	month := time.Month((encoded >> 12) & 0xF)
	year := int(encoded >> 16)
	return time.Date(year, month, day, 0, 0, 0, 0, time.Local)
}

func encodeThingsDate(t time.Time) int64 {
	return (int64(t.Year()) << 16) + (int64(t.Month()) << 12) + (int64(t.Day()) << 7)
}

// Things stores timestamps (creationDate, userModificationDate, stopDate,
// manualLogDate) as Unix seconds, despite Core Data's usual 2001 epoch.
func unixToTime(ts float64) time.Time {
	sec, frac := math.Modf(ts)
	return time.Unix(int64(sec), int64(frac*float64(time.Second)))
}

func timeToUnix(t time.Time) float64 {
	return float64(t.UnixNano()) / float64(time.Second)
}

func optionalTime(ts *float64) *time.Time {
	if ts == nil {
		return nil
	}
	t := unixToTime(*ts)
	return &t
}

func optionalThingsDate(encoded *int64) *time.Time {
	if encoded == nil || *encoded == 0 {
		return nil
	}
	t := decodeThingsDate(*encoded)
	return &t
}

// Task type constants
const (
	taskTypeTodo    = 0
	taskTypeProject = 1
	taskTypeHeading = 2
)

// Task status constants
const (
	taskStatusOpen      = 0
	taskStatusCanceled  = 2
	taskStatusCompleted = 3
)

func statusToDB(s Status) int {
	switch s {
	case StatusCompleted:
		return taskStatusCompleted
	case StatusCanceled:
		return taskStatusCanceled
	default:
		return taskStatusOpen
	}
}

func dbStatusToStatus(s int) Status {
	switch s {
	case taskStatusCompleted:
		return StatusCompleted
	case taskStatusCanceled:
		return StatusCanceled
	default:
		return StatusOpen
	}
}

const todosSelect = `
SELECT t.uuid, t.title, t.status, t.notes,
       t.startDate, t.deadline, t.creationDate, t.userModificationDate, t.stopDate,
       t.todayIndex, t.startBucket,
       COALESCE(p.title, hp.title), COALESCE(p.uuid, hp.uuid),
       a.title, a.uuid,
       GROUP_CONCAT(tag.title),
       h.title, h.uuid,
       t.start, t.reminderTime
FROM TMTask t
LEFT JOIN TMTask p ON t.project = p.uuid
LEFT JOIN TMArea a ON t.area = a.uuid
LEFT JOIN TMTaskTag tt ON t.uuid = tt.tasks
LEFT JOIN TMTag tag ON tt.tags = tag.uuid
LEFT JOIN TMTask h ON t.heading = h.uuid AND h.type = 2
LEFT JOIN TMTask hp ON h.project = hp.uuid AND hp.type = 1
`

// todoInTrash is true when a todo is in the Trash. Things sets `trashed`
// only on the item that was deleted, so todos inside a trashed project, or
// under a trashed heading, keep trashed = 0 themselves.
const todoInTrash = `(t.trashed = 1 OR COALESCE(p.trashed, 0) = 1 OR COALESCE(h.trashed, 0) = 1 OR COALESCE(hp.trashed, 0) = 1)`

// todosQuery selects todos that aren't in the Trash; callers append
// further AND conditions and a GROUP BY.
const todosQuery = todosSelect + "WHERE t.type = 0 AND NOT " + todoInTrash + "\n"

func (d *DB) scanTodos(rows *sql.Rows) ([]Todo, error) {
	var todos []Todo
	for rows.Next() {
		var (
			t            Todo
			status       int
			startDate    *int64
			deadline     *int64
			creationDate *float64
			modDate      *float64
			stopDate     *float64
			todayIndex   *int64
			startBucket  *int64
			projectName  *string
			projectID    *string
			areaName     *string
			areaID       *string
			tags         *string
			headingName  *string
			headingID    *string
			start        *int64
			reminderTime *int64
		)
		err := rows.Scan(&t.ID, &t.Name, &status, &t.Notes,
			&startDate, &deadline, &creationDate, &modDate, &stopDate,
			&todayIndex, &startBucket, &projectName, &projectID, &areaName, &areaID, &tags,
			&headingName, &headingID, &start, &reminderTime)
		if err != nil {
			return nil, fmt.Errorf("scan todo: %w", err)
		}
		t.Status = dbStatusToStatus(status)
		t.ActivationDate = optionalThingsDate(startDate)
		t.DueDate = optionalThingsDate(deadline)
		t.CreationDate = optionalTime(creationDate)
		t.ModificationDate = optionalTime(modDate)
		if stopDate != nil {
			st := unixToTime(*stopDate)
			if t.Status == StatusCompleted {
				t.CompletionDate = &st
			} else if t.Status == StatusCanceled {
				t.CancellationDate = &st
			}
		}
		if startBucket != nil {
			t.StartBucket = int(*startBucket)
		}
		if projectName != nil {
			t.ProjectName = *projectName
		}
		if projectID != nil {
			t.ProjectID = *projectID
		}
		if areaName != nil {
			t.AreaName = *areaName
		}
		if areaID != nil {
			t.AreaID = *areaID
		}
		if tags != nil {
			t.TagNames = *tags
		}
		if headingName != nil {
			t.HeadingName = *headingName
		}
		if headingID != nil {
			t.HeadingID = *headingID
		}
		if start != nil {
			t.Start = startName(*start)
		}
		if reminderTime != nil {
			t.Reminder = decodeReminder(*reminderTime)
		}
		todos = append(todos, t)
	}
	return todos, rows.Err()
}

// ListTodos returns todos from a named view.
func (d *DB) ListTodos(view string) ([]Todo, error) {
	today := encodeThingsDate(time.Now())

	var query string
	var args []interface{}

	switch strings.ToLower(view) {
	case "inbox":
		query = todosQuery + " AND t.start = 0 AND t.status = 0 GROUP BY t.uuid ORDER BY t.\"index\""
	case "today":
		query = todosQuery + " AND t.status = 0 AND t.startDate IS NOT NULL AND t.startDate <= ? GROUP BY t.uuid ORDER BY t.startBucket ASC, t.startDate DESC, t.todayIndex ASC"
		args = append(args, today)
	case "today-morning":
		query = todosQuery + " AND t.status = 0 AND t.startDate IS NOT NULL AND t.startDate <= ? AND t.startBucket = 0 GROUP BY t.uuid ORDER BY t.startDate DESC, t.todayIndex ASC"
		args = append(args, today)
	case "today-evening":
		query = todosQuery + " AND t.status = 0 AND t.startDate IS NOT NULL AND t.startDate <= ? AND t.startBucket = 1 GROUP BY t.uuid ORDER BY t.startDate DESC, t.todayIndex ASC"
		args = append(args, today)
	case "upcoming":
		query = todosQuery + ` AND t.status = 0
			AND (
				(t.startDate IS NOT NULL AND t.startDate > ?)
				OR (t.todayIndexReferenceDate IS NOT NULL AND t.todayIndexReferenceDate > ?)
				OR (t.rt1_instanceCreationStartDate IS NOT NULL AND t.rt1_instanceCreationStartDate > ?)
			)
			GROUP BY t.uuid
			ORDER BY COALESCE(t.startDate, t.todayIndexReferenceDate) IS NULL,
			         COALESCE(t.startDate, t.todayIndexReferenceDate, t.rt1_instanceCreationStartDate),
			         t.todayIndex ASC`
		args = append(args, today, today, today)
	case "anytime":
		query = todosQuery + " AND t.status = 0 AND t.start = 1 GROUP BY t.uuid ORDER BY t.\"index\""
	case "someday":
		query = todosQuery + ` AND t.status = 0 AND t.start = 2 AND t.startDate IS NULL
			AND t.project IS NULL
			AND (t.todayIndexReferenceDate IS NULL OR t.todayIndexReferenceDate <= ?)
			AND (t.rt1_instanceCreationStartDate IS NULL OR t.rt1_instanceCreationStartDate <= ?)
			GROUP BY t.uuid ORDER BY t."index"`
		args = append(args, today, today)
	case "logbook":
		query = todosQuery + " AND t.status IN (2, 3) GROUP BY t.uuid ORDER BY t.stopDate DESC LIMIT 50"
	case "trash":
		// Only todos deleted themselves, as Things' Trash lists them: todos
		// in a trashed project stay inside it there.
		query = todosSelect + "WHERE t.type = 0 AND t.trashed = 1" +
			" GROUP BY t.uuid ORDER BY t.userModificationDate DESC LIMIT 50"
	case "tomorrow":
		tomorrow := encodeThingsDate(time.Now().AddDate(0, 0, 1))
		query = todosQuery + " AND t.status = 0 AND t.startDate = ? GROUP BY t.uuid ORDER BY t.\"index\""
		args = append(args, tomorrow)
	default:
		return nil, fmt.Errorf("unknown view: %s", view)
	}

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query %s: %w", view, err)
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// ListTodosWithCompleted returns todos from a named view, including items
// completed or canceled but not yet logged. Things tracks the log cutoff in
// TMSettings.manualLogDate — items with stopDate > manualLogDate are still
// visible in views; items at or before the cutoff have been "logged away."
func (d *DB) ListTodosWithCompleted(view string) ([]Todo, error) {
	today := encodeThingsDate(time.Now())

	// Subquery for the log cutoff timestamp.
	logCutoff := `(SELECT manualLogDate FROM TMSettings LIMIT 1)`

	var query string
	var args []interface{}

	switch strings.ToLower(view) {
	case "inbox":
		query = todosQuery + ` AND t.start = 0 AND (
				t.status = 0
				OR (t.status IN (2, 3) AND t.stopDate > ` + logCutoff + `)
			) GROUP BY t.uuid ORDER BY t.status ASC, t."index"`
	case "today":
		query = todosQuery + ` AND t.startDate IS NOT NULL AND t.startDate <= ? AND (
				t.status = 0
				OR (t.status IN (2, 3) AND t.stopDate > ` + logCutoff + `)
			) GROUP BY t.uuid ORDER BY t.status ASC, t.startBucket ASC, t.startDate DESC, t.todayIndex ASC`
		args = append(args, today)
	case "upcoming":
		query = todosQuery + ` AND (
				(t.status = 0 AND (
					(t.startDate IS NOT NULL AND t.startDate > ?)
					OR (t.todayIndexReferenceDate IS NOT NULL AND t.todayIndexReferenceDate > ?)
					OR (t.rt1_instanceCreationStartDate IS NOT NULL AND t.rt1_instanceCreationStartDate > ?)
				))
				OR (t.status IN (2, 3) AND t.stopDate > ` + logCutoff + `
					AND t.startDate IS NOT NULL AND t.startDate > ?)
			) GROUP BY t.uuid
			ORDER BY t.status ASC,
			         COALESCE(t.startDate, t.todayIndexReferenceDate) IS NULL,
			         COALESCE(t.startDate, t.todayIndexReferenceDate, t.rt1_instanceCreationStartDate),
			         t.todayIndex ASC`
		args = append(args, today, today, today, today)
	case "anytime":
		query = todosQuery + ` AND t.start = 1 AND (
				t.status = 0
				OR (t.status IN (2, 3) AND t.stopDate > ` + logCutoff + `)
			) GROUP BY t.uuid ORDER BY t.status ASC, t."index"`
	case "someday":
		query = todosQuery + ` AND t.start = 2 AND t.startDate IS NULL AND t.project IS NULL
			AND (t.todayIndexReferenceDate IS NULL OR t.todayIndexReferenceDate <= ?)
			AND (t.rt1_instanceCreationStartDate IS NULL OR t.rt1_instanceCreationStartDate <= ?)
			AND (
				t.status = 0
				OR (t.status IN (2, 3) AND t.stopDate > ` + logCutoff + `)
			) GROUP BY t.uuid ORDER BY t.status ASC, t."index"`
		args = append(args, today, today)
	default:
		return d.ListTodos(view)
	}

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query %s with completed: %w", view, err)
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// ListProjectTodos returns todos belonging to a project, matched by UUID or title.
func (d *DB) ListProjectTodos(titleOrID string) ([]Todo, error) {
	query := todosQuery + ` AND (p.uuid = ? OR p.title = ? OR hp.uuid = ? OR hp.title = ?) AND t.status = 0 GROUP BY t.uuid ORDER BY t."index"`
	rows, err := d.db.Query(query, titleOrID, titleOrID, titleOrID, titleOrID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// ListProjectTodosWithCompleted returns open todos plus recently completed/canceled
// todos belonging to a project, matched by UUID or title.
func (d *DB) ListProjectTodosWithCompleted(titleOrID string) ([]Todo, error) {
	logCutoff := `(SELECT manualLogDate FROM TMSettings LIMIT 1)`
	query := todosQuery + ` AND (p.uuid = ? OR p.title = ? OR hp.uuid = ? OR hp.title = ?) AND (
			t.status = 0
			OR (t.status IN (2, 3) AND t.stopDate > ` + logCutoff + `)
		) GROUP BY t.uuid ORDER BY t.status ASC, t."index"`
	rows, err := d.db.Query(query, titleOrID, titleOrID, titleOrID, titleOrID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// ListAreaTodos returns todos belonging to an area, matched by UUID or title.
func (d *DB) ListAreaTodos(titleOrID string) ([]Todo, error) {
	query := todosQuery + " AND (a.uuid = ? OR a.title = ?) AND t.status = 0 GROUP BY t.uuid ORDER BY t.\"index\""
	rows, err := d.db.Query(query, titleOrID, titleOrID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// ListAreaTodosWithCompleted returns open todos plus recently completed/canceled
// todos belonging to an area, matched by UUID or title.
func (d *DB) ListAreaTodosWithCompleted(titleOrID string) ([]Todo, error) {
	logCutoff := `(SELECT manualLogDate FROM TMSettings LIMIT 1)`
	query := todosQuery + ` AND (a.uuid = ? OR a.title = ?) AND (
			t.status = 0
			OR (t.status IN (2, 3) AND t.stopDate > ` + logCutoff + `)
		) GROUP BY t.uuid ORDER BY t.status ASC, t."index"`
	rows, err := d.db.Query(query, titleOrID, titleOrID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// ListTagTodos returns todos with a specific tag, matched by UUID or title.
func (d *DB) ListTagTodos(titleOrID string) ([]Todo, error) {
	query := todosQuery + " AND (tag.uuid = ? OR tag.title = ?) AND t.status = 0 GROUP BY t.uuid ORDER BY t.\"index\""
	rows, err := d.db.Query(query, titleOrID, titleOrID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// ListTagTodosWithCompleted returns open todos plus recently completed/canceled
// todos with a specific tag, matched by UUID or title.
func (d *DB) ListTagTodosWithCompleted(titleOrID string) ([]Todo, error) {
	logCutoff := `(SELECT manualLogDate FROM TMSettings LIMIT 1)`
	query := todosQuery + ` AND (tag.uuid = ? OR tag.title = ?) AND (
			t.status = 0
			OR (t.status IN (2, 3) AND t.stopDate > ` + logCutoff + `)
		) GROUP BY t.uuid ORDER BY t.status ASC, t."index"`
	rows, err := d.db.Query(query, titleOrID, titleOrID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// GetTodo returns a single todo by UUID or title, including checklist items.
// GetTodo returns the todo titleOrID names, resolved as resolve.go
// describes: an exact id, or a title that names one live todo.
func (d *DB) GetTodo(titleOrID string) (*Todo, error) {
	id, err := d.resolveTodoID(titleOrID)
	if err != nil {
		return nil, err
	}
	query := todosQuery + " AND t.uuid = ? GROUP BY t.uuid"
	rows, err := d.db.Query(query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	todos, err := d.scanTodos(rows)
	if err != nil {
		return nil, err
	}
	if len(todos) == 0 {
		return nil, fmt.Errorf("todo not found: %s", titleOrID)
	}
	todo := &todos[0]
	items, err := d.ListChecklistItems(todo.ID)
	if err != nil {
		return nil, err
	}
	todo.ChecklistItems = items
	return todo, nil
}

// ListLogbook returns completed and canceled todos and finished projects, as
// Things' Logbook shows them, newest first, with checklist items filled in.
// Offset and limit apply after the merge, so projects count toward them.
func (d *DB) ListLogbook(opts LogbookOptions) ([]Todo, error) {
	limit := opts.Limit
	if limit == 0 {
		limit = 50
	}

	var filter string
	var args []interface{}
	if opts.Since != nil {
		filter += " AND t.stopDate >= ?"
		args = append(args, timeToUnix(*opts.Since))
	}
	if opts.Until != nil {
		filter += " AND t.stopDate < ?"
		args = append(args, timeToUnix(*opts.Until))
	}

	todoFilter, todoArgs := filter, append([]interface{}{}, args...)
	projectFilter, projectArgs := filter, append([]interface{}{}, args...)
	scope := func(todo, project string, arg interface{}) {
		todoFilter += todo
		todoArgs = append(todoArgs, arg)
		projectFilter += project
		projectArgs = append(projectArgs, arg)
	}
	const hasTag = " AND EXISTS (SELECT 1 FROM TMTaskTag x WHERE x.tasks = t.uuid AND x.tags = ?)"
	if opts.ProjectID != "" {
		scope(" AND COALESCE(p.uuid, hp.uuid) = ?", " AND t.uuid = ?", opts.ProjectID)
	}
	if opts.AreaID != "" {
		scope(" AND COALESCE(t.area, p.area, hp.area) = ?", " AND t.area = ?", opts.AreaID)
	}
	if opts.TagID != "" {
		scope(hasTag, hasTag, opts.TagID)
	}
	if opts.Status != nil {
		scope(" AND t.status = ?", " AND t.status = ?", statusToDB(*opts.Status))
	}

	rows, err := d.db.Query(todosQuery+" AND t.status IN (2, 3)"+todoFilter+" GROUP BY t.uuid", todoArgs...)
	if err != nil {
		return nil, fmt.Errorf("query logbook: %w", err)
	}
	todos, err := d.scanTodos(rows)
	rows.Close()
	if err != nil {
		return nil, err
	}

	checklists, err := d.checklistItemsByTask()
	if err != nil {
		return nil, err
	}
	for i := range todos {
		todos[i].ChecklistItems = checklists[todos[i].ID]
	}

	projects, err := d.listFinishedProjects(projectFilter, projectArgs)
	if err != nil {
		return nil, err
	}
	todos = append(todos, projects...)

	sort.SliceStable(todos, func(i, j int) bool {
		return stopTime(todos[i]).After(stopTime(todos[j]))
	})

	if opts.Offset >= len(todos) {
		return nil, nil
	}
	todos = todos[opts.Offset:]
	if limit > 0 && limit < len(todos) {
		todos = todos[:limit]
	}
	return todos, nil
}

// listFinishedProjects returns completed and canceled projects as Todos, so
// they can sit in the logbook beside the todos.
func (d *DB) listFinishedProjects(filter string, args []interface{}) ([]Todo, error) {
	rows, err := d.db.Query(`
		SELECT t.uuid, COALESCE(t.title, ''), t.status, COALESCE(t.notes, ''),
		       t.creationDate, t.stopDate, a.title, a.uuid,
		       GROUP_CONCAT(tag.title)
		FROM TMTask t
		LEFT JOIN TMArea a ON t.area = a.uuid
		LEFT JOIN TMTaskTag tt ON t.uuid = tt.tasks
		LEFT JOIN TMTag tag ON tt.tags = tag.uuid
		WHERE t.type = 1 AND t.trashed = 0 AND t.status IN (2, 3)`+filter+`
		GROUP BY t.uuid`, args...)
	if err != nil {
		return nil, fmt.Errorf("query finished projects: %w", err)
	}
	defer rows.Close()

	var projects []Todo
	for rows.Next() {
		var (
			t                Todo
			status           int
			creationDate     *float64
			stopDate         *float64
			areaName, areaID *string
			tags             *string
		)
		if err := rows.Scan(&t.ID, &t.Name, &status, &t.Notes, &creationDate, &stopDate,
			&areaName, &areaID, &tags); err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		t.IsProject = true
		t.Status = dbStatusToStatus(status)
		t.CreationDate = optionalTime(creationDate)
		if stopDate != nil {
			st := unixToTime(*stopDate)
			if t.Status == StatusCompleted {
				t.CompletionDate = &st
			} else {
				t.CancellationDate = &st
			}
		}
		if areaName != nil {
			t.AreaName = *areaName
		}
		if areaID != nil {
			t.AreaID = *areaID
		}
		if tags != nil {
			t.TagNames = *tags
		}
		projects = append(projects, t)
	}
	return projects, rows.Err()
}

// checklistItemsByTask loads every checklist item at once, keyed by todo.
func (d *DB) checklistItemsByTask() (map[string][]ChecklistItem, error) {
	rows, err := d.db.Query(`
		SELECT task, uuid, COALESCE(title, ''), status
		FROM TMChecklistItem
		ORDER BY task, "index"
	`)
	if err != nil {
		return nil, fmt.Errorf("query checklist items: %w", err)
	}
	defer rows.Close()

	items := map[string][]ChecklistItem{}
	for rows.Next() {
		var task string
		var item ChecklistItem
		var status int
		if err := rows.Scan(&task, &item.ID, &item.Name, &status); err != nil {
			return nil, err
		}
		item.Status = dbStatusToStatus(status)
		items[task] = append(items[task], item)
	}
	return items, rows.Err()
}

// stopTime is when a finished todo or project was completed or canceled.
func stopTime(t Todo) time.Time {
	if t.CompletionDate != nil {
		return *t.CompletionDate
	}
	if t.CancellationDate != nil {
		return *t.CancellationDate
	}
	return time.Time{}
}

// ListProjects returns all open projects.
func (d *DB) ListProjects() ([]Project, error) {
	rows, err := d.db.Query(`
		SELECT t.uuid, t.title, t.status, COALESCE(t.notes, ''),
		       COALESCE(a.title, ''), t.startDate, t.deadline,
		       GROUP_CONCAT(tag.title)
		FROM TMTask t
		LEFT JOIN TMArea a ON t.area = a.uuid
		LEFT JOIN TMTaskTag tt ON t.uuid = tt.tasks
		LEFT JOIN TMTag tag ON tt.tags = tag.uuid
		WHERE t.type = 1 AND t.trashed = 0 AND t.status = 0
		GROUP BY t.uuid
		ORDER BY t."index"
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []Project
	for rows.Next() {
		var p Project
		var status int
		var startDate, deadline *int64
		var tags *string
		if err := rows.Scan(&p.ID, &p.Name, &status, &p.Notes, &p.AreaName, &startDate, &deadline, &tags); err != nil {
			return nil, err
		}
		p.Status = dbStatusToStatus(status)
		p.ActivationDate = optionalThingsDate(startDate)
		p.DueDate = optionalThingsDate(deadline)
		if tags != nil {
			p.TagNames = *tags
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

// GetProject returns a project by UUID or title.
// GetProject returns the live project titleOrID names, resolved as
// resolve.go describes. Trashed projects aren't found.
func (d *DB) GetProject(titleOrID string) (*Project, error) {
	id, err := d.resolveProjectID(titleOrID)
	if err != nil {
		return nil, err
	}
	row := d.db.QueryRow(`
		SELECT t.uuid, t.title, t.status, COALESCE(t.notes, ''),
		       COALESCE(a.title, ''), t.startDate, t.deadline,
		       GROUP_CONCAT(tag.title)
		FROM TMTask t
		LEFT JOIN TMArea a ON t.area = a.uuid
		LEFT JOIN TMTaskTag tt ON t.uuid = tt.tasks
		LEFT JOIN TMTag tag ON tt.tags = tag.uuid
		WHERE t.uuid = ? AND t.type = 1
		GROUP BY t.uuid
	`, id)
	var p Project
	var status int
	var startDate, deadline *int64
	var tags *string
	if err := row.Scan(&p.ID, &p.Name, &status, &p.Notes, &p.AreaName, &startDate, &deadline, &tags); err != nil {
		return nil, fmt.Errorf("project not found: %s", titleOrID)
	}
	p.Status = dbStatusToStatus(status)
	p.ActivationDate = optionalThingsDate(startDate)
	p.DueDate = optionalThingsDate(deadline)
	if tags != nil {
		p.TagNames = *tags
	}
	return &p, nil
}

// ListAreas returns all areas ordered by index.
func (d *DB) ListAreas() ([]Area, error) {
	rows, err := d.db.Query(`SELECT uuid, title FROM TMArea ORDER BY "index"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var areas []Area
	for rows.Next() {
		var a Area
		if err := rows.Scan(&a.ID, &a.Name); err != nil {
			return nil, err
		}
		areas = append(areas, a)
	}
	return areas, rows.Err()
}

// GetArea returns an area by ID or name.
func (d *DB) GetArea(idOrName string) (*Area, error) {
	row := d.db.QueryRow(`SELECT uuid, title FROM TMArea WHERE uuid = ? OR title = ? LIMIT 1`, idOrName, idOrName)
	var a Area
	if err := row.Scan(&a.ID, &a.Name); err != nil {
		return nil, fmt.Errorf("area not found: %s", idOrName)
	}
	return &a, nil
}

// ListChecklistItems returns checklist items for a todo, ordered by index.
func (d *DB) ListChecklistItems(todoID string) ([]ChecklistItem, error) {
	rows, err := d.db.Query(`
		SELECT uuid, COALESCE(title, ''), status
		FROM TMChecklistItem
		WHERE task = ?
		ORDER BY "index"
	`, todoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []ChecklistItem
	for rows.Next() {
		var item ChecklistItem
		var status int
		if err := rows.Scan(&item.ID, &item.Name, &status); err != nil {
			return nil, err
		}
		item.Status = dbStatusToStatus(status)
		items = append(items, item)
	}
	return items, rows.Err()
}

// SearchTodos returns open todos matching a query against title and notes.
func (d *DB) SearchTodos(query string) ([]Todo, error) {
	like := "%" + query + "%"
	q := todosQuery + " AND t.status = 0 AND (t.title LIKE ? OR t.notes LIKE ?) GROUP BY t.uuid ORDER BY t.userModificationDate DESC LIMIT 50"
	rows, err := d.db.Query(q, like, like)
	if err != nil {
		return nil, fmt.Errorf("search todos: %w", err)
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// ListTags returns all tags.
func (d *DB) ListTags() ([]Tag, error) {
	rows, err := d.db.Query(`
		SELECT t.uuid, t.title, COALESCE(p.title, '')
		FROM TMTag t
		LEFT JOIN TMTag p ON t.parent = p.uuid
		ORDER BY t."index"
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tags []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.ParentTag); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

// AuthToken is the URL scheme's auth token as Things stores it
// (TMSettings.uriSchemeAuthenticationToken), or "" when there is none or the
// column doesn't exist in this version of Things.
func (d *DB) AuthToken() (string, error) {
	var token *string
	err := d.db.QueryRow(`SELECT uriSchemeAuthenticationToken FROM TMSettings LIMIT 1`).Scan(&token)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || strings.Contains(err.Error(), "no such column") {
			return "", nil
		}
		return "", fmt.Errorf("read auth token: %w", err)
	}
	if token == nil {
		return "", nil
	}
	return strings.TrimSpace(*token), nil
}

// TodosTitled returns the live todos with exactly this title, open or not.
func (d *DB) TodosTitled(title string) ([]Todo, error) {
	rows, err := d.db.Query(todosQuery+" AND t.title = ? GROUP BY t.uuid", title)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return d.scanTodos(rows)
}

// startName names TMTask.start: 0 Inbox, 1 Anytime, 2 Someday.
func startName(v int64) string {
	switch v {
	case 0:
		return "inbox"
	case 1:
		return "anytime"
	case 2:
		return "someday"
	}
	return ""
}

// decodeReminder reads TMTask.reminderTime, a packed time of day, as HH:MM.
func decodeReminder(v int64) string {
	if v == 0 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", (v>>26)&0x1F, (v>>20)&0x3F)
}

// Usage counts what deleting a tag or an area would touch. Items already in
// the Trash aren't counted.
type Usage struct {
	OpenTodos, FinishedTodos, Projects, Areas, ChildTags int
}

func (d *DB) count(query string, args ...any) (int, error) {
	var n int
	err := d.db.QueryRow(query, args...).Scan(&n)
	return n, err
}

// TagUsage counts the todos, projects, areas and child tags carrying a tag.
func (d *DB) TagUsage(tagID string) (Usage, error) {
	var u Usage
	var err error
	tagged := ` AND EXISTS (SELECT 1 FROM TMTaskTag x WHERE x.tasks = t.uuid AND x.tags = ?)`
	todos := `SELECT COUNT(DISTINCT t.uuid) FROM TMTask t
		LEFT JOIN TMTask p ON t.project = p.uuid
		LEFT JOIN TMTask h ON t.heading = h.uuid AND h.type = 2
		LEFT JOIN TMTask hp ON h.project = hp.uuid AND hp.type = 1
		WHERE t.type = 0 AND NOT ` + todoInTrash + tagged
	if u.OpenTodos, err = d.count(todos+` AND t.status = 0`, tagID); err != nil {
		return u, err
	}
	if u.FinishedTodos, err = d.count(todos+` AND t.status IN (2, 3)`, tagID); err != nil {
		return u, err
	}
	if u.Projects, err = d.count(`SELECT COUNT(*) FROM TMTask t WHERE t.type = 1 AND t.trashed = 0`+tagged, tagID); err != nil {
		return u, err
	}
	if u.Areas, err = d.count(`SELECT COUNT(*) FROM TMAreaTag WHERE tags = ?`, tagID); err != nil {
		return u, err
	}
	u.ChildTags, err = d.count(`SELECT COUNT(*) FROM TMTag WHERE parent = ?`, tagID)
	return u, err
}

// AreaUsage counts an area's projects and the todos in it: filed in the
// area, in its projects, or under those projects' headings.
func (d *DB) AreaUsage(areaID string) (Usage, error) {
	var u Usage
	var err error
	todos := `SELECT COUNT(DISTINCT t.uuid) FROM TMTask t
		LEFT JOIN TMTask p ON t.project = p.uuid
		LEFT JOIN TMTask h ON t.heading = h.uuid AND h.type = 2
		LEFT JOIN TMTask hp ON h.project = hp.uuid AND hp.type = 1
		WHERE t.type = 0 AND NOT ` + todoInTrash + ` AND COALESCE(t.area, p.area, hp.area) = ?`
	if u.OpenTodos, err = d.count(todos+` AND t.status = 0`, areaID); err != nil {
		return u, err
	}
	if u.FinishedTodos, err = d.count(todos+` AND t.status IN (2, 3)`, areaID); err != nil {
		return u, err
	}
	u.Projects, err = d.count(`SELECT COUNT(*) FROM TMTask WHERE type = 1 AND trashed = 0 AND area = ?`, areaID)
	return u, err
}
