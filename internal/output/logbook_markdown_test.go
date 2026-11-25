package output

import (
	"testing"
	"time"

	"github.com/danott/things-cli/internal/things"
)

func at(day string, hour int) *time.Time {
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		panic(err)
	}
	t = t.Add(time.Duration(hour) * time.Hour)
	return &t
}

func TestLogbookMarkdown(t *testing.T) {
	todos := []things.Todo{
		{
			Name:           "Buy tile",
			Status:         things.StatusCompleted,
			CompletionDate: at("2024-05-02", 15),
			TagNames:       "Read later,Errand",
			ProjectName:    "Kitchen Remodel",
		},
		{
			Name:           "Kitchen Remodel",
			Status:         things.StatusCompleted,
			CompletionDate: at("2024-05-02", 9),
			IsProject:      true,
			Notes:          "The whole thing.  \n\nSee https://example.com/plan.",
		},
		{
			Name:             "Archive #team-channel",
			Status:           things.StatusCanceled,
			CancellationDate: at("2024-04-28", 12),
			ChecklistItems: []things.ChecklistItem{
				{Name: "Export history", Status: things.StatusCompleted},
				{Name: "Tell the team", Status: things.StatusOpen},
				{Name: "Delete it", Status: things.StatusCanceled},
				{Name: "  ", Status: things.StatusOpen},
			},
		},
		{
			Name:           "",
			Status:         things.StatusCompleted,
			CompletionDate: at("2024-04-28", 8),
		},
	}

	want := `# Logbook

## 2024-05-02

- [x] Buy tile #Errand #Read-later #kitchen-remodel

- [x] Kitchen Remodel

  The whole thing.

  See <https://example.com/plan>.

## 2024-04-28

- [-] Archive \#team-channel

  - [x] Export history
  - [ ] Tell the team
  - [-] Delete it

- [x] Untitled
`
	if got := LogbookMarkdown(todos); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestLogbookMarkdownTightList(t *testing.T) {
	todos := []things.Todo{
		{Name: "One", Status: things.StatusCompleted, CompletionDate: at("2024-05-02", 10)},
		{Name: "Two", Status: things.StatusCompleted, CompletionDate: at("2024-05-02", 9)},
	}
	want := "# Logbook\n\n## 2024-05-02\n\n- [x] One\n- [x] Two\n"
	if got := LogbookMarkdown(todos); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHashtag(t *testing.T) {
	cases := map[string]string{
		"Home Projects":  "#home-projects",
		"Mom's Birthday": "#moms-birthday",
		"Mom’s Birthday": "#moms-birthday",
		"Q2 / Planning!": "#q2-planning",
		"Café Führer":    "#café-führer",
		"🏠":              "",
		"":               "",
	}
	for in, want := range cases {
		if got := Hashtag(in); got != want {
			t.Errorf("Hashtag(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEscapingHashtags(t *testing.T) {
	cases := map[string]string{
		"Archive #team-channel":       `Archive \#team-channel`,
		"Reply (#direct message)":     `Reply (\#direct message)`,
		"Pull Request #200 is merged": `Pull Request \#200 is merged`,
		"C# is fine, so is a # alone": "C# is fine, so is a # alone",
		"<https://example.com/#frag>": "<https://example.com/#frag>",
	}
	for in, want := range cases {
		if got := escapingHashtags(in); got != want {
			t.Errorf("escapingHashtags(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBracketingLinks(t *testing.T) {
	cases := map[string]string{
		"See https://example.com.":                "See <https://example.com>.",
		"(see https://example.com/a_(b))":         "(see <https://example.com/a_(b)>)",
		"Open things:///show?id=today now":        "Open <things:///show?id=today> now",
		"Already <https://example.com>":           "Already <https://example.com>",
		"A [link](https://example.com) stays":     "A [link](https://example.com) stays",
		"ia-writer://open?path=Now:%20/prayer.md": "<ia-writer://open?path=Now:%20/prayer.md>",
		"No links here":                           "No links here",
	}
	for in, want := range cases {
		if got := bracketingLinks(in); got != want {
			t.Errorf("bracketingLinks(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLogbookMarkdownTagsTheArea(t *testing.T) {
	todos := []things.Todo{
		{Name: "Renew passport", Status: things.StatusCompleted, CompletionDate: at("2024-05-02", 10), AreaName: "Personal Admin"},
		{Name: "Kitchen Remodel", Status: things.StatusCompleted, CompletionDate: at("2024-05-02", 9), IsProject: true, AreaName: "Home"},
		{Name: "Buy tile", Status: things.StatusCompleted, CompletionDate: at("2024-05-02", 8), ProjectName: "Kitchen Remodel", AreaName: "Home"},
	}
	want := "# Logbook\n\n## 2024-05-02\n\n- [x] Renew passport #personal-admin\n- [x] Kitchen Remodel #home\n- [x] Buy tile #kitchen-remodel\n"
	if got := LogbookMarkdown(todos); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
