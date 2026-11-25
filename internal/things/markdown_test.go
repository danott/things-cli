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
	_, opts, checklist, err := ParseTodoMarkdownForUpdate(doc)
	if err != nil {
		t.Fatal(err)
	}
	OmitUnchangedTodoFields(&opts, current)
	payload, err := BuildTodoUpdateJSON(current.ID, opts, checklist)
	if err != nil {
		t.Fatal(err)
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
	if len(checklist) != 2 || !checklist[0].Completed || checklist[1].Completed {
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
			if attrs["title"] != td.Name {
				t.Errorf("title = %v", attrs["title"])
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
	doc := strings.Replace(TodoToMarkdown(td), "when: 2026-11-23", "when: 2026-11-30", 1)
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
