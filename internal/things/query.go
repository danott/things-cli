package things

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// TodoQuery is one list of todos: a view, a project or an area, optionally
// narrowed by a tag, or every todo with a tag on its own. Project, Area and
// TagID are ids; resolve names first (GetProject, ResolveArea, ResolveTag).
type TodoQuery struct {
	View, Project, Area string // at most one
	TagID               string // narrows them, or stands alone
	// GroupToday orders Today by project and area within each bucket, as
	// Things does with Settings > Group to-dos in Today by project/area.
	GroupToday bool
	// IncludeCompleted adds todos completed or canceled since Things last
	// moved them to the Logbook (TMSettings.manualLogDate), after the open
	// ones.
	IncludeCompleted bool
}

// ListViews are the views a TodoQuery takes.
var ListViews = []string{"inbox", "today", "upcoming", "anytime", "someday", "trash",
	"tomorrow", "deadlines", "repeating", "today-morning", "today-evening"}

// Validate checks the query names one scope.
func (q TodoQuery) Validate() error {
	n := 0
	for _, v := range []string{q.View, q.Project, q.Area} {
		if v != "" {
			n++
		}
	}
	if n > 1 {
		return errors.New("give one of project, area or view")
	}
	if n == 0 && q.TagID == "" {
		return errors.New("give a project, an area, a view or a tag")
	}
	if q.View != "" {
		for _, v := range ListViews {
			if v == q.View {
				return nil
			}
		}
		return fmt.Errorf("unknown view %q", q.View)
	}
	return nil
}

// scope is a list's predicate and order, without the status.
type scope struct {
	pred  string
	args  []any
	order string
	// group orders before the status, so with completed todos each group
	// (a project's headings) lists its open todos first.
	group string
	// donePred replaces pred for finished todos (Upcoming shows only
	// finished ones still dated ahead); "" means pred.
	donePred string
	doneArgs []any
}

const byIndex = `t."index"`

// parentOrder sorts by where a todo sits, in sidebar order: loose, then
// projects without an area, then each area's loose todos and projects.
const parentOrder = `COALESCE(p.uuid, hp.uuid, ga.uuid) IS NOT NULL,
	ga.uuid IS NOT NULL, ga."index",
	COALESCE(p.uuid, hp.uuid) IS NOT NULL, COALESCE(p."index", hp."index")`

// bySidebar is Anytime's and Someday's order (it matches JXA's Anytime):
// loose todos first, then each project without an area, then each area
// with its loose todos and its projects, as the sidebar lists them; within
// a project, its root, then each heading.
const bySidebar = `COALESCE(p.uuid, hp.uuid, ga.uuid) IS NOT NULL,
	ga.uuid IS NOT NULL, ga."index",
	COALESCE(p.uuid, hp.uuid) IS NOT NULL, COALESCE(p."index", hp."index"),
	h.uuid IS NOT NULL, h."index", t."index"`

func (q TodoQuery) scope(now time.Time) (scope, error) {
	today := encodeThingsDate(now)
	switch {
	case q.Project != "":
		// Todos at the project's root first, then each heading in order.
		return scope{pred: "COALESCE(p.uuid, hp.uuid) = ?", args: []any{q.Project},
			group: `(t.heading IS NOT NULL), h."index"`, order: byIndex}, nil
	case q.Area != "":
		// As Things orders an area's loose todos (matches JXA area.toDos()):
		// Anytime before Someday, then by date, then Today's order.
		return scope{pred: "t.area = ?", args: []any{q.Area},
			order: `(t.start <> 1), COALESCE(t.startDate, t.rt1_nextInstanceStartDate),
				CASE WHEN t.start <> 1 THEN t.todayIndex END, t."index"`}, nil
	case q.View == "":
		return scope{pred: "1 = 1", order: byIndex}, nil
	}
	todayPred := "t.startDate IS NOT NULL AND t.startDate <= ?"
	todayOrder := "t.startDate DESC, t.todayIndex ASC"
	switch q.View {
	case "inbox":
		return scope{pred: "t.start = 0", order: byIndex}, nil
	case "today":
		if q.GroupToday {
			return scope{pred: todayPred, args: []any{today}, order: "t.startBucket ASC, " + parentOrder + ", " + todayOrder}, nil
		}
		return scope{pred: todayPred, args: []any{today}, order: "t.startBucket ASC, " + todayOrder}, nil
	case "today-morning":
		return scope{pred: todayPred + " AND t.startBucket = 0", args: []any{today}, order: todayOrder}, nil
	case "today-evening":
		return scope{pred: todayPred + " AND t.startBucket = 1", args: []any{today}, order: todayOrder}, nil
	case "upcoming":
		return scope{
			pred: `((t.startDate IS NOT NULL AND t.startDate > ?)
				OR (t.todayIndexReferenceDate IS NOT NULL AND t.todayIndexReferenceDate > ?)
				OR (t.rt1_instanceCreationStartDate IS NOT NULL AND t.rt1_instanceCreationStartDate > ?))`,
			args: []any{today, today, today},
			order: `COALESCE(t.startDate, t.todayIndexReferenceDate) IS NULL,
				COALESCE(t.startDate, t.todayIndexReferenceDate, t.rt1_instanceCreationStartDate),
				t.todayIndex ASC`,
			donePred: "t.startDate IS NOT NULL AND t.startDate > ?",
			doneArgs: []any{today},
		}, nil
	case "anytime":
		// Not the todos of a Someday project, which Things keeps out.
		return scope{pred: "t.start = 1 AND COALESCE(p.start, hp.start, 1) <> 2", order: bySidebar}, nil
	case "someday":
		return scope{pred: `t.start = 2 AND t.startDate IS NULL AND t.rt1_recurrenceRule IS NULL
			AND COALESCE(p.start, hp.start, 1) <> 2
			AND (t.todayIndexReferenceDate IS NULL OR t.todayIndexReferenceDate <= ?)
			AND (t.rt1_instanceCreationStartDate IS NULL OR t.rt1_instanceCreationStartDate <= ?)`,
			args: []any{today, today}, order: bySidebar}, nil
	case "tomorrow":
		// Todos dated tomorrow and templates whose next date is tomorrow,
		// as Things' Tomorrow list shows them.
		tomorrow := encodeThingsDate(now.AddDate(0, 0, 1))
		return scope{pred: `(t.startDate = ? OR (t.rt1_recurrenceRule IS NOT NULL AND t.rt1_nextInstanceStartDate = ?))`,
			args: []any{tomorrow, tomorrow}, order: `t.todayIndex ASC, t."index"`}, nil
	case "deadlines":
		// Real deadlines: a template's 4001-01-01 placeholder isn't one.
		return scope{pred: "t.deadline IS NOT NULL AND t.deadline < ? AND t.rt1_recurrenceRule IS NULL",
			args:  []any{encodeThingsDate(time.Date(4000, 1, 1, 0, 0, 0, 0, time.Local))},
			order: `t.deadline, t.todayIndex, t."index"`}, nil
	case "repeating":
		return scope{pred: "t.rt1_recurrenceRule IS NOT NULL",
			order: `t.rt1_nextInstanceStartDate IS NULL, t.rt1_nextInstanceStartDate, t."index"`}, nil
	}
	return scope{}, fmt.Errorf("unknown view %q", q.View)
}

// tagClause keeps todos carrying a tag. It's an EXISTS, not a filter on the
// joined tag rows, so each todo keeps all its tags.
const tagClause = " AND EXISTS (SELECT 1 FROM TMTaskTag x WHERE x.tasks = t.uuid AND x.tags = ?)"

// Todos returns the list q names, in Things' order.
func (d *DB) Todos(q TodoQuery) ([]Todo, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	var query string
	var args []any
	tag := ""
	if q.TagID != "" {
		tag = tagClause
	}
	switch q.View {
	case "trash":
		// Todos and projects deleted themselves, newest first, as Things'
		// Trash lists them: todos in a trashed project stay inside it there.
		query = todosSelect + "WHERE t.type IN (0, 1) AND t.trashed = 1" + tag +
			" GROUP BY t.uuid ORDER BY t.userModificationDate DESC"
	default:
		s, err := q.scope(time.Now())
		if err != nil {
			return nil, err
		}
		if q.IncludeCompleted {
			done, doneArgs := s.pred, s.args
			if s.donePred != "" {
				done, doneArgs = s.donePred, s.doneArgs
			}
			query = todosQuery + " AND ((t.status = 0 AND " + s.pred + ") OR (t.status IN (2, 3) AND t.stopDate > " +
				"(SELECT manualLogDate FROM TMSettings LIMIT 1) AND " + done + "))" + tag +
				" GROUP BY t.uuid ORDER BY " + prefix(s.group) + "t.status ASC, " + s.order
			args = append(append(args, s.args...), doneArgs...)
		} else {
			query = todosQuery + " AND t.status = 0 AND " + s.pred + tag + " GROUP BY t.uuid ORDER BY " + prefix(s.group) + s.order
			args = append(args, s.args...)
		}
	}
	if q.TagID != "" {
		args = append(args, q.TagID)
	}
	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query todos: %w", err)
	}
	todos, err := d.scanTodos(rows)
	rows.Close()
	if err == nil && q.View == "someday" && q.TagID == "" {
		return d.withSomedayProjects(todos)
	}
	if err != nil || q.View != "deadlines" || q.TagID != "" {
		return todos, err
	}
	// Deadlines lists projects with a deadline too, merged by date.
	projects, err := d.ListProjects()
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		if p.DueDate != nil && p.DueDate.Year() < 4000 {
			todos = append(todos, Todo{ID: p.ID, Name: p.Name, Status: p.Status, DueDate: p.DueDate,
				AreaID: p.AreaID, AreaName: p.AreaName, TagNames: p.TagNames, IsProject: true})
		}
	}
	sort.SliceStable(todos, func(i, j int) bool { return todos[i].DueDate.Before(*todos[j].DueDate) })
	return todos, nil
}

// ListTodos returns the open todos in a view.
func (d *DB) ListTodos(view string) ([]Todo, error) {
	return d.Todos(TodoQuery{View: strings.ToLower(view)})
}

func prefix(group string) string {
	if group == "" {
		return ""
	}
	return group + ", "
}

// withSomedayProjects adds open, undated Someday projects as project rows,
// as Things' Someday list shows them (their todos stay out of Anytime).
func (d *DB) withSomedayProjects(todos []Todo) ([]Todo, error) {
	rows, err := d.db.Query(projectSelect + `
		WHERE t.type = 1 AND t.trashed = 0 AND t.status = 0 AND t.start = 2 AND t.startDate IS NULL
		GROUP BY t.uuid ORDER BY t."index"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects, err := scanProjects(rows)
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		todos = append(todos, Todo{ID: p.ID, Name: p.Name, Status: p.Status, Notes: p.Notes, Start: "someday",
			AreaID: p.AreaID, AreaName: p.AreaName, TagNames: p.TagNames, IsProject: true})
	}
	return todos, nil
}
