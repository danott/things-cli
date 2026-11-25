package output

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/danott/things-cli/internal/things"
)

// PrintLogbookText writes the logbook for a quick read in a terminal: a
// `Mon 2006-01-02` header per local day, newest first, then one row per
// item: `x` completed, `-` canceled, and ` (project)` after a finished
// project. Days are grouped as the Markdown export groups them. With
// verbose, ids follow in a column.
//
// todos must be sorted newest first, as ListLogbook returns them.
func PrintLogbookText(w io.Writer, todos []things.Todo, verbose bool) {
	var tw *tabwriter.Writer
	day := ""
	for _, t := range todos {
		if d := logbookStopTime(t).Local(); d.Format("2006-01-02") != day {
			if tw != nil {
				tw.Flush()
				fmt.Fprintln(w)
			}
			day = d.Format("2006-01-02")
			fmt.Fprintf(w, "%s\n\n", d.Format("Mon 2006-01-02"))
			tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		}
		mark := "x"
		if t.Status == things.StatusCanceled {
			mark = "-"
		}
		name := t.Name
		if t.IsProject {
			name += " (project)"
		}
		if verbose {
			fmt.Fprintf(tw, "%s %s\t%s\n", mark, name, t.ID)
		} else {
			fmt.Fprintf(tw, "%s %s\n", mark, name)
		}
	}
	if tw != nil {
		tw.Flush()
	}
}
