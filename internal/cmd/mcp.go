package cmd

import (
	"github.com/danott/things-cli/internal/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

func newMCPCmd(version string) *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run a Model Context Protocol server over stdio",
		Long: `Run a Model Context Protocol server over stdio, for Claude Code, Claude
Desktop and other MCP clients. It reads from the Things database and writes
through the URL scheme, with the same Markdown todo document todo show prints.

Claude Code, with the things skill:
  things setup claude

Or by hand:
  claude mcp add --scope user things -- "$(command -v things)" mcp`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := getDB()
			if err != nil {
				return err
			}
			srv := mcpserver.New(mcpserver.Options{Store: store, Version: version})
			return srv.Run(cmd.Context(), &mcp.StdioTransport{})
		},
	}
}
