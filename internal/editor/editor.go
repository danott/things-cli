package editor

import (
	"fmt"
	"os"
	"os/exec"
)

// Command returns the user's preferred editor: $VISUAL, then $EDITOR, then vi.
// It may carry arguments, such as "code --wait".
func Command() string {
	if e := os.Getenv("VISUAL"); e != "" {
		return e
	}
	if e := os.Getenv("EDITOR"); e != "" {
		return e
	}
	return "vi"
}

// Cmd runs the editor on path through the shell, as git does, so an editor
// set with arguments ("code --wait") works.
func Cmd(path string) *exec.Cmd {
	ed := Command()
	return exec.Command("sh", "-c", ed+` "$@"`, ed, path)
}

// Open writes content to a temp file, opens it in the editor,
// waits for the editor to exit, and returns the saved contents.
func Open(content string) (string, error) {
	f, err := os.CreateTemp("", "things-*.md")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	defer os.Remove(f.Name())

	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return "", fmt.Errorf("write temp file: %w", err)
	}
	f.Close()

	cmd := Cmd(f.Name())
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("editor: %w", err)
	}

	result, err := os.ReadFile(f.Name())
	if err != nil {
		return "", fmt.Errorf("read temp file: %w", err)
	}
	return string(result), nil
}
