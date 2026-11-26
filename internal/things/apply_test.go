package things

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type memStore struct{ todos map[string]*Todo }

func (m *memStore) GetTodo(id string) (*Todo, error) {
	t, ok := m.todos[id]
	if !ok {
		return nil, errors.New("not found")
	}
	c := *t
	return &c, nil
}

func (m *memStore) TodosTitled(title string) ([]Todo, error) {
	var out []Todo
	for _, t := range m.todos {
		if t.Name == title {
			out = append(out, *t)
		}
	}
	return out, nil
}

func fastApplier(s ApplyStore) Applier {
	return Applier{Store: s, Timeout: 20 * time.Millisecond, Interval: time.Millisecond}
}

func TestApplierNamesWhatDidntApply(t *testing.T) {
	s := &memStore{todos: map[string]*Todo{"a": {ID: "a", Name: "A"}}}
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	checks := UpdateChecks(UpdateTodoOptions{Title: "B", When: "2026-12-01", Deadline: "2026-12-24", Tags: "x"}, now)
	write := func() error { s.todos["a"].Name = "B"; return nil } // Things applies only the title
	_, _, err := fastApplier(s).Update(context.Background(), "a", write, checks)
	if !errors.Is(err, ErrNotApplied) {
		t.Fatalf("err = %v", err)
	}
	for _, want := range []string{"when (asked 2026-12-01, has none)", "deadline (asked 2026-12-24, has none)", "tags (asked x, has none)"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q lacks %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "title") {
		t.Errorf("title applied, but named: %v", err)
	}
}

func TestApplierHeadingOnlyIsANote(t *testing.T) {
	s := &memStore{todos: map[string]*Todo{"a": {ID: "a", Name: "A", ProjectName: "P"}}}
	got, note, err := fastApplier(s).Update(context.Background(), "a", func() error { return nil },
		UpdateChecks(UpdateTodoOptions{List: "P", Heading: "Missing"}, time.Now()))
	if err != nil || got == nil || !strings.Contains(note, `"Missing"`) {
		t.Errorf("got %v, note %q, err %v", got, note, err)
	}
}

func TestApplierCreateNeedsANewTodo(t *testing.T) {
	s := &memStore{todos: map[string]*Todo{"old": {ID: "old", Name: "Same"}}}
	_, _, err := fastApplier(s).Create(context.Background(), "Same", func() error { return nil }, nil)
	if err == nil || !strings.Contains(err.Error(), "no new todo") {
		t.Errorf("dropped create = %v", err)
	}
	made, _, err := fastApplier(s).Create(context.Background(), "Same", func() error {
		s.todos["new"] = &Todo{ID: "new", Name: "Same"}
		return nil
	}, nil)
	if err != nil || made.ID != "new" {
		t.Errorf("create = %v, %v", made, err)
	}
}

func TestAppendedNotesCheck(t *testing.T) {
	c := AppendedNotesCheck("fail")
	for notes, want := range map[string]bool{"fail": true, "Tests still fail": false, "Tests\n\nfail": true, "Tests\nfail ": true} {
		if got := c.OK(&Todo{Notes: notes}); got != want {
			t.Errorf("%q: %v", notes, got)
		}
	}
}
