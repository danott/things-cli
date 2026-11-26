package things

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const defaultTimeout = 10 * time.Second

func RunJXA(script string) (json.RawMessage, error) {
	return RunJXAWithTimeout(script, defaultTimeout)
}

func RunJXAWithTimeout(script string, timeout time.Duration) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "osascript", "-l", "JavaScript")
	cmd.Stdin = strings.NewReader(script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("JXA script timed out after %s", timeout)
		}
		return nil, fmt.Errorf("JXA: %s: %w", strings.TrimSpace(stderr.String()), err)
	}

	raw := bytes.TrimSpace(stdout.Bytes())
	if len(raw) == 0 {
		return json.RawMessage("null"), nil
	}
	return json.RawMessage(raw), nil
}

// RunAppleScript executes an AppleScript string and returns the output.
func RunAppleScript(script string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "osascript", "-e", script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("AppleScript timed out after %s", defaultTimeout)
		}
		return "", fmt.Errorf("AppleScript: %s: %w", strings.TrimSpace(stderr.String()), err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// AppleScript is a script for osascript -e. Builders return it so a
// --dry-run can print exactly what Run would execute.
type AppleScript string

func (s AppleScript) String() string { return string(s) }

// Run executes the script.
func (s AppleScript) Run() error {
	_, err := RunAppleScript(string(s))
	return err
}

// CreateTag returns the AppleScript that creates a new tag.
func CreateTag(name string, parentTag string) AppleScript {
	if parentTag != "" {
		script := fmt.Sprintf(`tell application "Things3" to make new tag with properties {name:"%s", parent tag:tag "%s"}`,
			escapeJS(name), escapeJS(parentTag))
		return AppleScript(script)
	}
	script := fmt.Sprintf(`tell application "Things3" to make new tag with properties {name:"%s"}`, escapeJS(name))
	return AppleScript(script)
}

// RenameTag returns the AppleScript that renames a tag.
func RenameTag(oldName, newName string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to set name of tag "%s" to "%s"`,
		escapeJS(oldName), escapeJS(newName))
	return AppleScript(script)
}

// DeleteTag returns the AppleScript that deletes a tag by id.
func DeleteTag(id string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to delete tag id "%s"`, escapeJS(id))
	return AppleScript(script)
}

// CreateArea returns the AppleScript that creates a new area.
func CreateArea(name string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to make new area with properties {name:"%s"}`, escapeJS(name))
	return AppleScript(script)
}

// RenameArea returns the AppleScript that renames an area.
func RenameArea(oldName, newName string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to set name of area "%s" to "%s"`,
		escapeJS(oldName), escapeJS(newName))
	return AppleScript(script)
}

// DeleteArea returns the AppleScript that deletes an area by id; its items go to the Trash.
func DeleteArea(id string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to delete area id "%s"`, escapeJS(id))
	return AppleScript(script)
}

// CompleteProject returns the AppleScript that marks a project as completed.
func CompleteProject(id string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to set status of project id "%s" to completed`, escapeJS(id))
	return AppleScript(script)
}

// CancelProject returns the AppleScript that marks a project as canceled.
func CancelProject(id string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to set status of project id "%s" to canceled`, escapeJS(id))
	return AppleScript(script)
}

// DeleteProject returns the AppleScript that moves a project to Trash.
func DeleteProject(id string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to delete project id "%s"`, escapeJS(id))
	return AppleScript(script)
}

// CompleteTodo returns the AppleScript that marks a todo as completed.
func CompleteTodo(id string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to set status of to do id "%s" to completed`, escapeJS(id))
	return AppleScript(script)
}

// CancelTodo returns the AppleScript that marks a todo as canceled.
func CancelTodo(id string) AppleScript {
	script := fmt.Sprintf(`tell application "Things3" to set status of to do id "%s" to canceled`, escapeJS(id))
	return AppleScript(script)
}

// DeleteTodo returns the AppleScript that moves a todo to the Trash.
func DeleteTodo(id string) AppleScript {
	// `delete` can't find a completed or canceled to-do; moving it to the
	// Trash works for every status.
	script := fmt.Sprintf(`tell application "Things3" to move to do id "%s" to list "Trash"`, escapeJS(id))
	return AppleScript(script)
}

// LogCompletedScript is the AppleScript LogCompleted runs: Things' own
// "log completed now" command, the same as Items > Log Completed.
const LogCompletedScript AppleScript = `tell application "Things3" to log completed now`

// LogCompleted moves completed and canceled items to the Logbook now. It
// advances TMSettings.manualLogDate, the cutoff the DB reads use to tell
// logged items from completed-but-unlogged ones.
func LogCompleted() error {
	return LogCompletedScript.Run()
}

// GetThingsVersion returns the Things app version.
func GetThingsVersion() (string, error) {
	return RunAppleScript(`tell application "Things3" to return version`)
}

func escapeJS(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, "\r", `\r`)
	return s
}

// MoveTodoToInbox returns the AppleScript that moves a todo to the Inbox,
// which the URL scheme can't do. It clears its project, area and heading.
func MoveTodoToInbox(id string) AppleScript {
	return AppleScript(fmt.Sprintf(`tell application "Things3" to move to do id "%s" to list id "TMInboxListSource"`, escapeJS(id)))
}
