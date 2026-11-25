package things

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Script is a script a command can print under --dry-run or run.
type Script interface {
	String() string
	Run() error
}

// JXAScript is JavaScript for osascript -l JavaScript.
type JXAScript string

func (s JXAScript) String() string { return string(s) }

// Run executes the script.
func (s JXAScript) Run() error {
	_, err := RunJXA(string(s))
	return err
}

// FinishOptions is what FinishTodo and FinishProject set, in order: the
// whole notes (when Notes is set), the status, then the completion or
// cancellation date (when At is set).
type FinishOptions struct {
	Status Status // StatusCompleted or StatusCanceled
	Notes  *string
	At     *time.Time
}

// FinishTodo returns the JXA that completes or cancels a todo with a note
// and a date in one script. Setting status before the date matters: Things
// stamps the date when the status changes.
func FinishTodo(id string, o FinishOptions) JXAScript { return finish("toDos", id, o) }

// FinishProject is FinishTodo for a project.
func FinishProject(id string, o FinishOptions) JXAScript { return finish("projects", id, o) }

func finish(collection, id string, o FinishOptions) JXAScript {
	lit := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	var b strings.Builder
	fmt.Fprintf(&b, "const item = Application(\"Things3\").%s.byId(%s);\n", collection, lit(id))
	if o.Notes != nil {
		fmt.Fprintf(&b, "item.notes = %s;\n", lit(*o.Notes))
	}
	dateProp := "completionDate"
	if o.Status == StatusCanceled {
		dateProp = "cancellationDate"
	}
	fmt.Fprintf(&b, "item.status = %s;\n", lit(string(o.Status)))
	if o.At != nil {
		fmt.Fprintf(&b, "item.%s = new Date(%s);\n", dateProp, lit(o.At.Format(time.RFC3339)))
	}
	b.WriteString("\"ok\";")
	return JXAScript(b.String())
}
