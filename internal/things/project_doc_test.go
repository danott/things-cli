package things

import (
	"encoding/json"
	"testing"
)

func TestParseProjectMarkdown(t *testing.T) {
	src := "---\narea: Work\ntags: Big, Q2\nprogress: 1/3\n---\n\n# Q2 Planning\n\nProject notes.\n\n- [ ] Kickoff\n\n## Research\n\n- [ ] Market analysis\n  Notes for this todo.\n  Second line.\n- [x] Competitor review\n\n### Build\n\n- [-] Dropped\n\n## Empty\n\n2 logged items\n"
	d, err := ParseProjectMarkdown(src)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Q2 Planning" || d.Notes != "Project notes." || d.Area != "Work" {
		t.Errorf("doc = %+v", d)
	}
	payload, err := d.CreateJSON()
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatal(err)
	}
	want := `[{"attributes":{"area":"Work","items":[` +
		`{"attributes":{"title":"Kickoff"},"type":"to-do"},` +
		`{"attributes":{"title":"Research"},"type":"heading"},` +
		`{"attributes":{"notes":"Notes for this todo.\nSecond line.","title":"Market analysis"},"type":"to-do"},` +
		`{"attributes":{"completed":true,"title":"Competitor review"},"type":"to-do"},` +
		`{"attributes":{"title":"Build"},"type":"heading"},` +
		`{"attributes":{"canceled":true,"title":"Dropped"},"type":"to-do"},` +
		`{"attributes":{"title":"Empty"},"type":"heading"}],` +
		`"notes":"Project notes.","tags":["Big","Q2"],"title":"Q2 Planning"},"type":"project"}]`
	if payload != want {
		t.Errorf("payload\n%s\nwant\n%s", payload, want)
	}
}

func TestParseProjectMarkdownErrors(t *testing.T) {
	for _, src := range []string{
		"Notes but no title\n",
		"# T\n\n## H\n  indented under a heading\n",
		"# T\n\n- [ ] A\nstray text\n",
	} {
		if _, err := ParseProjectMarkdown(src); err == nil {
			t.Errorf("%q parsed", src)
		}
	}
}

func TestProjectPageRoundTrips(t *testing.T) {
	p := &Project{ID: "p", Name: "Kitchen", Status: StatusOpen, AreaName: "Home", Notes: "N",
		Progress:    &Progress{Done: 1, Total: 3},
		Headings:    []Heading{{ID: "h", Name: "Tiles"}},
		Todos:       []Todo{{Name: "Plan"}, {Name: "Buy", HeadingID: "h"}},
		LoggedCount: 1}
	d, err := ParseProjectMarkdown(ProjectToMarkdown(p))
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Kitchen" || d.Area != "Home" || len(d.Items) != 3 || d.Items[1].Heading != "Tiles" || d.Items[2].Title != "Buy" {
		t.Errorf("round trip = %+v", d)
	}
}
