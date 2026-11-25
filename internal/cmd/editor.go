package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/danott/things-cli/internal/editor"
	"github.com/spf13/cobra"
)

// openInEditor writes content to a temp file, opens it in $VISUAL or $EDITOR,
// waits for the editor to exit, and returns the saved contents.
func openInEditor(content string) (string, error) {
	return editor.Open(content)
}

// readDocument reads a todo document from a file, or from stdin for "-".
func readDocument(path string) (string, error) {
	var b []byte
	var err error
	if path == "-" {
		b, err = io.ReadAll(os.Stdin)
	} else {
		b, err = os.ReadFile(path)
	}
	if err != nil {
		return "", fmt.Errorf("read document: %w", err)
	}
	return string(b), nil
}

// exclusiveWith marks each of fields as not combinable with flag, pair by
// pair: one call with every name would also make the fields exclude each
// other.
func exclusiveWith(cmd *cobra.Command, flag string, fields ...string) {
	for _, f := range fields {
		cmd.MarkFlagsMutuallyExclusive(flag, f)
	}
}
