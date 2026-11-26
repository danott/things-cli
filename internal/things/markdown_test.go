package things

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func headingTodo() *Todo {
	when := time.Date(2026, 11, 23, 0, 0, 0, 0, time.Local)
	return &Todo{
		ID:             "todo1",
		Name:           "Write tests",
		Status:         StatusOpen,
		Notes:          "Some notes",
		TagNames:       "work",
		ActivationDate: &when,
		ProjectID:      "proj1",
		ProjectName:    "Project One",
		AreaID:         "area1",
		AreaName:       "Area One",
		HeadingID:      "head1",
		HeadingName:    "Heading One",
		ChecklistItems: []ChecklistItem{
			{Name: "first", Status: StatusCompleted},
			{Name: "second", Status: StatusOpen},
		},
	}
}

// updateAttrs runs a document through the update path (parse, omit unchanged
// fields, build JSON) and returns the attributes Things would receive.
func updateAttrs(t *testing.T, doc string, current *Todo) map[string]any {
	t.Helper()
	change, _, err := DiffTodo(current, doc)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := change.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if payload == "" {
		return map[string]any{}
	}
	var ops []struct {
		Attributes map[string]any `json:"attributes"`
	}
	if err := json.Unmarshal([]byte(payload), &ops); err != nil {
		t.Fatal(err)
	}
	return ops[0].Attributes
}

func TestTodoToMarkdownEmitsHeading(t *testing.T) {
	md := TodoToMarkdown(headingTodo())
	for _, want := range []string{"list: Project One\n", "heading: Heading One\n"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestTodoMarkdownRoundTripParsesHeading(t *testing.T) {
	_, opts, checklist, err := ParseTodoMarkdownForUpdate(TodoToMarkdown(headingTodo()))
	if err != nil {
		t.Fatal(err)
	}
	if opts.List != "Project One" || opts.Heading != "Heading One" {
		t.Errorf("list/heading = %q/%q", opts.List, opts.Heading)
	}
	if len(checklist) != 2 || checklist[0].Status != StatusCompleted || checklist[1].Status != StatusOpen {
		t.Errorf("checklist = %+v", checklist)
	}
}

func TestUnchangedRoundTripDoesNotMove(t *testing.T) {
	cases := map[string]*Todo{
		"under heading": headingTodo(),
		"project root": func() *Todo {
			td := headingTodo()
			td.HeadingID, td.HeadingName = "", ""
			return td
		}(),
		"area only": func() *Todo {
			td := headingTodo()
			td.ProjectID, td.ProjectName, td.HeadingID, td.HeadingName = "", "", "", ""
			return td
		}(),
		"inbox": func() *Todo {
			td := headingTodo()
			td.ProjectID, td.ProjectName, td.AreaID, td.AreaName, td.HeadingID, td.HeadingName = "", "", "", "", "", ""
			return td
		}(),
	}
	for name, td := range cases {
		t.Run(name, func(t *testing.T) {
			attrs := updateAttrs(t, TodoToMarkdown(td), td)
			for _, k := range []string{"list", "list-id", "heading", "heading-id", "when"} {
				if v, ok := attrs[k]; ok {
					t.Errorf("unchanged document sends %s = %v", k, v)
				}
			}
			if len(attrs) != 0 {
				t.Errorf("unchanged document sends %v", attrs)
			}
		})
	}
}

func TestChangedHeadingSendsPlacement(t *testing.T) {
	td := headingTodo()
	doc := strings.Replace(TodoToMarkdown(td), "heading: Heading One", "heading: Heading Two", 1)
	attrs := updateAttrs(t, doc, td)
	if attrs["list"] != "Project One" || attrs["heading"] != "Heading Two" {
		t.Errorf("list/heading = %v/%v", attrs["list"], attrs["heading"])
	}
}

func TestClearedHeadingSendsList(t *testing.T) {
	td := headingTodo()
	doc := strings.Replace(TodoToMarkdown(td), "heading: Heading One", "heading: ", 1)
	attrs := updateAttrs(t, doc, td)
	if attrs["list"] != "Project One" {
		t.Errorf("list = %v", attrs["list"])
	}
	if _, ok := attrs["heading"]; ok {
		t.Errorf("heading sent: %v", attrs["heading"])
	}
}

func TestChangedListSendsPlacement(t *testing.T) {
	td := headingTodo()
	doc := strings.Replace(TodoToMarkdown(td), "list: Project One", "list: Project Two", 1)
	attrs := updateAttrs(t, doc, td)
	if attrs["list"] != "Project Two" || attrs["heading"] != "Heading One" {
		t.Errorf("list/heading = %v/%v", attrs["list"], attrs["heading"])
	}
}

func TestMatchingIDsCountAsUnchanged(t *testing.T) {
	td := headingTodo()
	doc := strings.Replace(TodoToMarkdown(td), "heading: Heading One\n",
		"heading: Heading One\nlist-id: proj1\nheading-id: head1\n", 1)
	attrs := updateAttrs(t, doc, td)
	for _, k := range []string{"list", "list-id", "heading", "heading-id"} {
		if v, ok := attrs[k]; ok {
			t.Errorf("sends %s = %v", k, v)
		}
	}
}

func TestChangedWhenIsSent(t *testing.T) {
	td := headingTodo()
	doc := strings.Replace(TodoToMarkdown(td), "when: today", "when: 2026-11-30", 1)
	if attrs := updateAttrs(t, doc, td); attrs["when"] != "2026-11-30" {
		t.Errorf("when = %v", attrs["when"])
	}
}

func TestBlankTodoMarkdownRoundTripsHeading(t *testing.T) {
	doc := BlankTodoMarkdown("New todo")
	if !strings.Contains(doc, "heading: \n") {
		t.Fatalf("template missing heading:\n%s", doc)
	}
	doc = strings.Replace(doc, "list: \n", "list: Project One\n", 1)
	doc = strings.Replace(doc, "heading: \n", "heading: Heading One\n", 1)
	title, opts, _, err := ParseTodoMarkdown(doc)
	if err != nil {
		t.Fatal(err)
	}
	if title != "New todo" || opts.List != "Project One" || opts.Heading != "Heading One" {
		t.Errorf("title/list/heading = %q/%q/%q", title, opts.List, opts.Heading)
	}
	u := AddTodo(title, opts).Build()
	if !strings.Contains(u, "heading=Heading%20One") {
		t.Errorf("add URL missing heading: %s", u)
	}
}

func TestFullDocumentRoundTripsUnchanged(t *testing.T) {
	td := headingTodo()
	at := time.Date(2026, 11, 20, 9, 0, 0, 0, time.Local)
	td.CreationDate, td.ModificationDate, td.CompletionDate = &at, &at, &at
	td.StartBucket = StartBucketEvening
	td.ChecklistItems[0].ID, td.ChecklistItems[1].ID = "c1", "c2"

	doc := TodoToMarkdown(td)
	for _, want := range []string{"project-id: proj1\n", "area-id: area1\n", "when: evening\n", "created: 2026-11-20T09:00:00", "completed: 2026-11-20T09:00:00"} {
		if !strings.Contains(doc, want) {
			t.Errorf("document lacks %q:\n%s", want, doc)
		}
	}
	for _, never := range []string{"list-id:", "heading-id:", "(c1)"} {
		if strings.Contains(doc, never) {
			t.Errorf("document has %q:\n%s", never, doc)
		}
	}

	attrs := updateAttrs(t, doc, td)
	for _, k := range []string{"when", "list", "heading", "list-id", "heading-id"} {
		if v, ok := attrs[k]; ok {
			t.Errorf("unchanged document sends %s = %v", k, v)
		}
	}
	if len(attrs) != 0 {
		t.Errorf("unchanged document sends %v", attrs)
	}

	// An edited checklist goes whole, with each item's title as written.
	doc = strings.Replace(doc, "- [ ] second", "- [ ] second, edited", 1)
	items, _ := updateAttrs(t, doc, td)["checklist-items"].([]any)
	var titles []string
	for _, it := range items {
		titles = append(titles, it.(map[string]any)["attributes"].(map[string]any)["title"].(string))
	}
	if strings.Join(titles, "|") != "first|second, edited" {
		t.Errorf("checklist titles = %v", titles)
	}
}

func TestRoundTripKeepsChecklistStatesAndNotes(t *testing.T) {
	cases := map[string]*Todo{
		"canceled items": {ID: "a", Name: "Trip", Status: StatusCompleted, ChecklistItems: []ChecklistItem{
			{Name: "Pack", Status: StatusCompleted}, {Name: "Rent car", Status: StatusCanceled}, {Name: "Snacks", Status: StatusOpen}}},
		"task list in notes": {ID: "b", Name: "Review", Status: StatusOpen,
			Notes: "How it went:\n- [x] did it\n- [ ] follow up\n\\- [ ] already escaped"},
		"empty title, heading in notes": {ID: "c", Name: "", Status: StatusOpen, Notes: "# Section\n\nBody"},
		"indented first line":           {ID: "d", Name: "Code", Status: StatusOpen, Notes: "    indented code\nnext"},
	}
	for name, td := range cases {
		t.Run(name, func(t *testing.T) {
			title, opts, checklist, err := ParseTodoMarkdownForUpdate(TodoToMarkdown(td))
			if err != nil {
				t.Fatal(err)
			}
			if title != td.Name || opts.Notes != td.Notes {
				t.Errorf("title/notes = %q/%q, want %q/%q", title, opts.Notes, td.Name, td.Notes)
			}
			if len(checklist) != len(td.ChecklistItems) {
				t.Fatalf("checklist = %+v", checklist)
			}
			for i, item := range td.ChecklistItems {
				if checklist[i].Title != item.Name || checklist[i].Status != item.Status {
					t.Errorf("item %d = %+v, want %s %s", i, checklist[i], item.Name, item.Status)
				}
			}
		})
	}
}

func TestCanceledItemsSendCanceled(t *testing.T) {
	td := &Todo{ID: "a", Name: "Trip", Status: StatusOpen, ChecklistItems: []ChecklistItem{{Name: "Rent car", Status: StatusCanceled}}}
	doc := TodoToMarkdown(td) + "- [ ] Pack\n"
	attrs := updateAttrs(t, doc, td)
	items := attrs["checklist-items"].([]any)
	if got := items[0].(map[string]any)["attributes"].(map[string]any); got["canceled"] != true {
		t.Errorf("item = %v", got)
	}
}

func TestParseChecklistMarks(t *testing.T) {
	_, _, checklist, err := ParseTodoMarkdownForUpdate("# T\n\n- [X] upper\n- [-] dropped\n- [x] done\n- [ ] open\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []Status{StatusCompleted, StatusCanceled, StatusCompleted, StatusOpen}
	for i, w := range want {
		if checklist[i].Status != w {
			t.Errorf("item %d = %s, want %s", i, checklist[i].Status, w)
		}
	}
}

func TestCRLFParsesLikeLF(t *testing.T) {
	lf := "---\nid: a\nstatus: open\nwhen: 2026-11-30\ntags: x\n---\n\n# Title\n\nNotes\n\n- [x] one\n"
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	t1, o1, c1, _ := ParseTodoMarkdownForUpdate(lf)
	t2, o2, c2, _ := ParseTodoMarkdownForUpdate(crlf)
	if t1 != t2 || o1.Notes != o2.Notes || o1.When != o2.When || o1.Tags != o2.Tags || len(c1) != len(c2) || t2 != "Title" {
		t.Errorf("LF %q %+v %v\nCRLF %q %+v %v", t1, o1, c1, t2, o2, c2)
	}
	if title, _, _, _ := ParseTodoMarkdown("---\n---\n\n# Empty frontmatter\n"); title != "Empty frontmatter" {
		t.Errorf("empty frontmatter title = %q", title)
	}
}

func TestStatusValues(t *testing.T) {
	for val, want := range map[string]Status{"open": StatusOpen, "Completed": StatusCompleted, " cancelled ": StatusCanceled, "canceled": StatusCanceled} {
		_, opts, _, err := ParseTodoMarkdownForUpdate("---\nstatus: " + val + "\n---\n\n# T\n")
		if err != nil || opts.Status == nil || *opts.Status != want {
			t.Errorf("status %q = %v, %v; want %s", val, opts.Status, err, want)
		}
	}
	if _, opts, _, err := ParseTodoMarkdownForUpdate("---\nstatus: \n---\n\n# T\n"); err != nil || opts.Status != nil {
		t.Errorf("blank status = %v, %v", opts.Status, err)
	}
	_, _, _, err := ParseTodoMarkdownForUpdate("---\nstatus: done\n---\n\n# T\n")
	if err == nil || !strings.Contains(err.Error(), "open, completed or canceled") {
		t.Errorf("status: done = %v", err)
	}
}

func TestDiffTodo(t *testing.T) {
	due := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	when := time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local)
	at := time.Now()
	for _, st := range []Status{StatusOpen, StatusCompleted, StatusCanceled} {
		td := &Todo{ID: "a", Name: "A", Status: st, Notes: "Notes  ", TagNames: "x, y", DueDate: &due, ActivationDate: &when,
			ChecklistItems: []ChecklistItem{{Name: "one", Status: StatusCompleted}, {Name: "two", Status: StatusCanceled}}}
		if st != StatusOpen {
			td.CompletionDate = &at
		}
		c, _, err := DiffTodo(td, TodoToMarkdown(td))
		if err != nil || !c.Empty() {
			p, _ := c.JSON()
			t.Errorf("unedited %s document sends %s (clear deadline %v), %v", st, p, c.ClearDeadline, err)
		}
	}

	td := &Todo{ID: "a", Name: "A", Status: StatusOpen, DueDate: &due, ActivationDate: &when}
	doc := TodoToMarkdown(td)
	c, _, _ := DiffTodo(td, strings.Replace(doc, "deadline: 2026-12-01", "deadline: ", 1))
	if !c.ClearDeadline || c.Deadline != "" {
		t.Errorf("blank deadline: %+v", c)
	}
	urls, _ := c.URLs("tok")
	if len(urls) != 1 || urls[0].Build() != "things:///update?auth-token=tok&deadline=&id=a" {
		t.Errorf("clear URL = %v", urls)
	}
	c, _, _ = DiffTodo(td, strings.Replace(doc, "when: 2026-11-30", "when: ", 1))
	if c.When != "anytime" {
		t.Errorf("blank when on a dated todo sends %q", c.When)
	}
	someday := &Todo{ID: "s", Name: "S", Status: StatusOpen}
	if c, _, _ := DiffTodo(someday, TodoToMarkdown(someday)); !c.Empty() {
		t.Errorf("Someday todo's blank when sends %+v", c)
	}
	// A key the document leaves out leaves its field alone.
	c, _, _ = DiffTodo(td, "---\nid: a\n---\n\n# A\n")
	if !c.Empty() {
		t.Errorf("missing keys changed %+v", c)
	}
}

func TestWhenString(t *testing.T) {
	past := time.Now().AddDate(0, 0, -2)
	future := time.Date(2099, 1, 2, 0, 0, 0, 0, time.Local)
	cases := []struct {
		name string
		todo Todo
		want string
	}{
		{"inbox", Todo{Status: StatusOpen, Start: "inbox"}, ""},
		{"anytime", Todo{Status: StatusOpen, Start: "anytime"}, "anytime"},
		{"someday", Todo{Status: StatusOpen, Start: "someday"}, "someday"},
		{"template", Todo{Status: StatusOpen, Start: "someday", Repeats: "template"}, ""},
		{"today, overdue", Todo{Status: StatusOpen, Start: "anytime", ActivationDate: &past}, "today"},
		{"evening", Todo{Status: StatusOpen, Start: "anytime", ActivationDate: &past, StartBucket: StartBucketEvening}, "evening"},
		{"future with reminder", Todo{Status: StatusOpen, ActivationDate: &future, Reminder: "09:30"}, "2099-01-02@09:30"},
		{"finished, dated", Todo{Status: StatusCompleted, ActivationDate: &past}, past.Format("2006-01-02")},
		{"finished, undated", Todo{Status: StatusCanceled, Start: "anytime"}, ""},
	}
	for _, c := range cases {
		if got := WhenString(&c.todo); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestUnchangedWhenWordsSendNothing(t *testing.T) {
	past := time.Now().AddDate(0, 0, -1)
	future := time.Date(2099, 1, 2, 0, 0, 0, 0, time.Local)
	for name, td := range map[string]*Todo{
		"evening":  {ID: "a", Name: "A", Status: StatusOpen, Start: "anytime", ActivationDate: &past, StartBucket: StartBucketEvening},
		"anytime":  {ID: "a", Name: "A", Status: StatusOpen, Start: "anytime"},
		"someday":  {ID: "a", Name: "A", Status: StatusOpen, Start: "someday"},
		"reminder": {ID: "a", Name: "A", Status: StatusOpen, Start: "anytime", ActivationDate: &future, Reminder: "20:00"},
		"template": {ID: "a", Name: "A", Status: StatusOpen, Start: "someday", Repeats: "template"},
	} {
		if attrs := updateAttrs(t, TodoToMarkdown(td), td); len(attrs) != 0 {
			t.Errorf("%s: unedited document sends %v", name, attrs)
		}
	}
}

func TestDecodeReminder(t *testing.T) {
	for v, want := range map[int64]string{9<<26 | 30<<20: "09:30", 20 << 26: "20:00", 0: ""} {
		if got := decodeReminder(v); got != want {
			t.Errorf("decodeReminder(%d) = %q, want %q", v, got, want)
		}
	}
}

func TestTemplateDocument(t *testing.T) {
	doc := TodoToMarkdown(&Todo{ID: "r", Name: "Weekly", Status: StatusOpen, Start: "someday", Repeats: "template"})
	if !strings.Contains(doc, "repeats: template\n") || !strings.Contains(doc, "when: \n") || strings.Contains(doc, "someday") {
		t.Errorf("template document:\n%s", doc)
	}
}
