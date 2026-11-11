// Package ide provides commands for initializing AI coding IDE
// configurations, enabling Claude Code, OpenCode, Crush, and Cursor
// to connect to harness's MCP server and use its development skills.
package ide

import (
	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

// NewCmdIDE returns the "ide" parent command with all IDE subcommands registered.
//
// Neither the parent nor any of its subcommands are registered as MCP tools.
// The "ide" command group is a local-only utility for setting up IDE
// configurations — it is never invoked remotely by an AI assistant.
func NewCmdIDE(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, cmdFactory func() *cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ide [command]",
		Short: "Initialize AI coding IDE configurations for harness integration",
		Long: `Initialize AI coding IDE configurations for harness integration.

Generates MCP server connection configs, slash commands (harness + commit),
a conventions routing skill, and — with --conventions — injects the harness
development conventions into each IDE's always-loaded file.

Supported IDEs:
  claude     Claude Code (by Anthropic)
  opencode   OpenCode
  crush      Crush (Code Crush)
  cursor     Cursor

Install to the user-global directory with --global (commands/skills/MCP
config land under ~/.claude, ~/.config/opencode, ~/.cursor, ~/.crush).`,
		Annotations: map[string]string{
			cobrax.AnnotationMCPTool: "false",
		},
		Run: func(cmd *cobra.Command, args []string) {
			_ = cmd.Help()
		},
	}

	cmd.AddCommand(
		NewCmdInit(f, ioStreams, cmdFactory),
	)

	return cmd
}
