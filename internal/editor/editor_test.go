package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenRunsAnEditorWithArguments(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake editor")
	// Fails unless its first argument is --wait; appends to the file it's given.
	body := "#!/bin/sh\n[ \"$1\" = --wait ] || exit 3\nprintf 'edited\\n' >> \"$2\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISUAL", "'"+script+"' --wait")
	got, err := Open("original\n")
	if err != nil {
		t.Fatal(err)
	}
	if got != "original\nedited\n" {
		t.Errorf("got %q", got)
	}
	if !strings.Contains(Command(), "--wait") {
		t.Errorf("Command() = %q", Command())
	}
}
