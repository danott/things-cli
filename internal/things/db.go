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
	return OpenDBAt(path)
}

// OpenDBAt opens the database at path, read-only.
func OpenDBAt(path string) (*DB, error) {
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
       COALESCE(a.title, ga.title), COALESCE(a.uuid, ga.uuid),
       GROUP_CONCAT(tag.title),
       h.title, h.uuid,
       t.start, t.reminderTime,
       CASE WHEN t.rt1_recurrenceRule IS NOT NULL THEN 'template'
            WHEN t.rt1_repeatingTemplate IS NOT NULL THEN 'instance' ELSE '' END,
       COALESCE(t.rt1_repeatingTemplate, ''), t.rt1_nextInstanceStartDate,
       COALESCE(t.rt1_instanceCreationPaused, 0), t.t2_deadlineOffset,
       t.type, t.trashed
FROM TMTask t
LEFT JOIN TMTask p ON t.project = p.uuid
LEFT JOIN TMArea a ON t.area = a.uuid
LEFT JOIN TMTaskTag tt ON t.uuid = tt.tasks
LEFT JOIN TMTag tag ON tt.tags = tag.uuid
LEFT JOIN TMTask h ON t.heading = h.uuid AND h.type = 2
LEFT JOIN TMTask hp ON h.project = hp.uuid AND hp.type = 1
LEFT JOIN TMArea ga ON ga.uuid = COALESCE(t.area, p.area, hp.area)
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
			repeats      string
			templateID   string
			nextDate     *int64
			paused       int
			dlOffset     *int64
			taskType     int
			trashed      int
		)
		err := rows.Scan(&t.ID, &t.Name, &status, &t.Notes,
			&startDate, &deadline, &creationDate, &modDate, &stopDate,
			&todayIndex, &startBucket, &projectName, &projectID, &areaName, &areaID, &tags,
			&headingName, &headingID, &start, &reminderTime, &repeats,
			&templateID, &nextDate, &paused, &dlOffset, &taskType, &trashed)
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
		t.Repeats = repeats
		t.RepeatingTemplateID = templateID
		applyRepeat(&t, nextDate, paused != 0, dlOffset)
		t.IsProject = taskType == taskTypeProject
		t.Trashed = trashed == 1
		todos = append(todos, t)
	}
	return todos, rows.Err()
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
	rows, err := d.db.Query(projectSelect + `
		WHERE t.type = 1 AND t.trashed = 0 AND t.status = 0
		GROUP BY t.uuid
		ORDER BY t."index"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanProjects(rows)
}

// GetProject returns a project by UUID or title.
// GetProject returns the live project titleOrID names, resolved as
// resolve.go describes. Trashed projects aren't found.
func (d *DB) GetProject(titleOrID string) (*Project, error) {
	id, err := d.resolveProjectID(titleOrID)
	if err != nil {
		return nil, err
	}
	rows, err := d.db.Query(projectSelect+` WHERE t.uuid = ? AND t.type = 1 GROUP BY t.uuid`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects, err := scanProjects(rows)
	if err != nil {
		return nil, err
	}
	if len(projects) == 0 {
		return nil, fmt.Errorf("project not found: %s", titleOrID)
	}
	return &projects[0], nil
}

const projectSelect = `
	SELECT t.uuid, t.title, t.status, COALESCE(t.notes, ''),
	       COALESCE(a.title, ''), COALESCE(a.uuid, ''), t.startDate, t.deadline,
	       GROUP_CONCAT(tag.title), t.creationDate, t.userModificationDate, t.stopDate,
	       COALESCE(t.untrashedLeafActionsCount, 0), COALESCE(t.openUntrashedLeafActionsCount, 0)
	FROM TMTask t
	LEFT JOIN TMArea a ON t.area = a.uuid
	LEFT JOIN TMTaskTag tt ON t.uuid = tt.tasks
	LEFT JOIN TMTag tag ON tt.tags = tag.uuid`

func scanProjects(rows *sql.Rows) ([]Project, error) {
	var projects []Project
	for rows.Next() {
		var p Project
		var status, total, open int
		var startDate, deadline *int64
		var created, modified, stop *float64
		var tags *string
		if err := rows.Scan(&p.ID, &p.Name, &status, &p.Notes, &p.AreaName, &p.AreaID, &startDate, &deadline,
			&tags, &created, &modified, &stop, &total, &open); err != nil {
			return nil, err
		}
		p.Status = dbStatusToStatus(status)
		p.ActivationDate = optionalThingsDate(startDate)
		p.DueDate = optionalThingsDate(deadline)
		p.CreationDate = optionalTime(created)
		p.ModificationDate = optionalTime(modified)
		if stop != nil {
			st := unixToTime(*stop)
			if p.Status == StatusCompleted {
				p.CompletionDate = &st
			} else if p.Status == StatusCanceled {
				p.CancellationDate = &st
			}
		}
		p.Progress = &Progress{Done: total - open, Total: total}
		if tags != nil {
			p.TagNames = *tags
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

// ProjectPage is GetProject plus what its page in Things shows: its open
// todos in order, its open headings (empty ones too) and how many of its
// items are in the Logbook.
func (d *DB) ProjectPage(titleOrID string) (*Project, error) {
	p, err := d.GetProject(titleOrID)
	if err != nil {
		return nil, err
	}
	rows, err := d.db.Query(`SELECT uuid, COALESCE(title, '') FROM TMTask
		WHERE type = 2 AND project = ? AND trashed = 0 AND status = 0 ORDER BY "index"`, p.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h Heading
		if err := rows.Scan(&h.ID, &h.Name); err != nil {
			rows.Close()
			return nil, err
		}
		p.Headings = append(p.Headings, h)
	}
	rows.Close()
	if p.Todos, err = d.Todos(TodoQuery{Project: p.ID}); err != nil {
		return nil, err
	}
	p.LoggedCount, err = d.count(`SELECT COUNT(DISTINCT t.uuid) FROM TMTask t
		LEFT JOIN TMTask h ON t.heading = h.uuid AND h.type = 2
		WHERE t.type = 0 AND t.trashed = 0 AND t.status IN (2, 3)
		  AND COALESCE(t.project, h.project) = ?
		  AND t.stopDate <= (SELECT manualLogDate FROM TMSettings LIMIT 1)`, p.ID)
	return p, err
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

// ProjectsTitled returns the ids of live projects with exactly this title.
func (d *DB) ProjectsTitled(title string) ([]string, error) {
	return d.names(`SELECT uuid FROM TMTask WHERE type = 1 AND trashed = 0 AND title = ?`, title)
}

// applyRepeat dates a repeating template by its next instance, as Upcoming
// shows it, and replaces its deadline (Things stores "a deadline on each
// repeat" as 4001-01-01) with the offset each instance gets.
func applyRepeat(t *Todo, nextDate *int64, paused bool, deadlineOffset *int64) {
	if t.DueDate != nil && t.DueDate.Year() >= 4000 {
		t.DueDate = nil
	}
	if t.Repeats != "template" {
		return
	}
	t.Repeating = true
	t.Paused = paused
	t.ActivationDate = optionalThingsDate(nextDate)
	t.DueDate = nil
	if deadlineOffset != nil {
		n := int(*deadlineOffset)
		t.DeadlineOffsetDays = &n
	}
}

// GroupTodayByParent reports Things' setting to group Today by project or
// area (TMSettings.groupTodayByParent).
func (d *DB) GroupTodayByParent() bool {
	var v *int
	if err := d.db.QueryRow(`SELECT groupTodayByParent FROM TMSettings LIMIT 1`).Scan(&v); err != nil || v == nil {
		return false
	}
	return *v == 1
}

// TrashedTodo returns a todo in the Trash by its exact id, which GetTodo
// won't find: titles and writes only ever reach live todos.
func (d *DB) TrashedTodo(id string) (*Todo, error) {
	rows, err := d.db.Query(todosSelect+"WHERE t.type = 0 AND t.uuid = ? GROUP BY t.uuid", id)
	if err != nil {
		return nil, err
	}
	todos, err := d.scanTodos(rows)
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(todos) == 0 {
		return nil, fmt.Errorf("todo not found: %s", id)
	}
	t := &todos[0]
	if t.ChecklistItems, err = d.ListChecklistItems(t.ID); err != nil {
		return nil, err
	}
	return t, nil
}

// TrashedProject returns a project in the Trash by its exact id.
func (d *DB) TrashedProject(id string) (*Project, error) {
	rows, err := d.db.Query(projectSelect+` WHERE t.uuid = ? AND t.type = 1 AND t.trashed = 1 GROUP BY t.uuid`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects, err := scanProjects(rows)
	if err != nil || len(projects) == 0 {
		return nil, fmt.Errorf("project not found: %s", id)
	}
	projects[0].Trashed = true
	return &projects[0], nil
}

// TrashCount is how many items the Trash lists.
func (d *DB) TrashCount() (int, error) {
	return d.count(`SELECT COUNT(*) FROM TMTask WHERE type IN (0, 1) AND trashed = 1`)
}
