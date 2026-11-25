package things

import (
	"strings"
	"testing"
)

func TestRedactedHidesToken(t *testing.T) {
	b := UpdateTodo("ABC", "SECRET123", UpdateTodoOptions{Title: "New"})
	got := b.Redacted()
	if strings.Contains(got, "SECRET123") {
		t.Fatalf("Redacted() leaks the token: %s", got)
	}
	if !strings.Contains(got, "auth-token=REDACTED") {
		t.Fatalf("Redacted() = %s, want auth-token=REDACTED", got)
	}
	if !strings.Contains(b.Build(), "auth-token=SECRET123") {
		t.Fatalf("Build() must keep the real token: %s", b.Build())
	}
	if want := strings.Replace(b.Build(), "SECRET123", "REDACTED", 1); got != want {
		t.Fatalf("Redacted() = %s, want %s", got, want)
	}
}

func TestRedactedWithoutToken(t *testing.T) {
	b := AddTodo("x", AddTodoOptions{})
	if b.Redacted() != b.Build() {
		t.Fatalf("Redacted() = %s, Build() = %s", b.Redacted(), b.Build())
	}
	if strings.Contains(b.Redacted(), "auth-token") {
		t.Fatalf("no token was set, got %s", b.Redacted())
	}
}

func TestRedactAuthToken(t *testing.T) {
	in := "No application knows how to open URL zzz:///update?auth-token=FAKESECRET&id=1 (Error)"
	got := RedactAuthToken(in)
	if strings.Contains(got, "FAKESECRET") || !strings.Contains(got, "auth-token=REDACTED&id=1") {
		t.Fatalf("RedactAuthToken(%q) = %q", in, got)
	}
}

func TestJSONHasUpdate(t *testing.T) {
	cases := map[string]bool{
		`[{"type":"to-do","attributes":{"title":"x"}}]`:                                     false,
		`[{"type":"to-do","operation":"create","attributes":{}}]`:                           false,
		`[{"type":"to-do","attributes":{}},{"type":"to-do","operation":"update","id":"A"}]`: true,
		`not json`: false,
	}
	for in, want := range cases {
		if got := JSONHasUpdate(in); got != want {
			t.Errorf("JSONHasUpdate(%s) = %v, want %v", in, got, want)
		}
	}
}
