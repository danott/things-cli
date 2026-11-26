package cmd

import (
	"fmt"

	"github.com/danott/things-cli/internal/things"
	"github.com/spf13/cobra"
)

func newProjectAddCmd() *cobra.Command {
	var opts things.AddProjectOptions
	var file string

	cmd := &cobra.Command{
		Use:   "add [title]",
		Short: "Add a new project",
		Long: `Add a new project. --file PATH (or - for stdin) builds it from a project
document, with headings and todos, in the format project show prints:

  # Q2 Planning

  Notes.

  ## Research

  - [ ] Market analysis
    Notes for this todo.

Headings can only be made with a new project; to add a todo under an existing
project's heading, use todo add --list <project> --heading <heading>.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file != "" {
				if len(args) == 1 {
					return fmt.Errorf("--file takes the title from the document, not an argument")
				}
				src, err := readDocument(file)
				if err != nil {
					return err
				}
				doc, err := things.ParseProjectMarkdown(src)
				if err != nil {
					return err
				}
				payload, err := doc.CreateJSON()
				if err != nil {
					return err
				}
				b := things.JSONCommand(payload, "", opts.Reveal)
				if flagDryRun {
					fmt.Fprintln(stdout, b.Redacted())
					return nil
				}
				return b.Open()
			}
			if len(args) == 0 {
				return fmt.Errorf("title required (or use --file)")
			}
			b := things.AddProject(args[0], opts)
			if flagDryRun {
				fmt.Fprintln(stdout, b.Redacted())
				return nil
			}
			return b.Open()
		},
	}

	cmd.Flags().StringVar(&opts.Notes, "notes", "", "project notes")
	cmd.Flags().StringVar(&opts.When, "when", "", "when to start")
	cmd.Flags().StringVar(&opts.Deadline, "deadline", "", "deadline (YYYY-MM-DD)")
	cmd.Flags().StringVar(&opts.Tags, "tags", "", "comma-separated tag names")
	cmd.Flags().StringVar(&opts.Area, "area", "", "area name")
	cmd.Flags().StringVar(&opts.AreaID, "area-id", "", "area ID")
	cmd.Flags().StringVar(&opts.Todos, "todos", "", "newline-separated todo titles to create as children")
	cmd.Flags().BoolVar(&opts.Reveal, "reveal", false, "navigate to the created project in Things")

	cmd.Flags().StringVar(&file, "file", "", "build the project from a Markdown document, with headings; - reads stdin")
	exclusiveWith(cmd, "file", "notes", "when", "deadline", "tags", "area", "area-id", "todos")

	return cmd
}
