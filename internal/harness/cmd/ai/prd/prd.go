// Package prd provides PRD management commands as MCP tools for AI
// coding assistants. These commands enable AI agents to read, track,
// and update Product Requirements Documents in a structured workflow.
//
// The "prd run" command is the main entry point for autonomous execution:
// it spawns a Claude Code agent per story in a Ralph Loop, handling
// retry, watchdog, and progress tracking automatically.
package prd

import (
	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

// flagTUI is the flag (registered on each subcommand) that opts into the
// bubbletea interactive display. When unset, the human path prints plain,
// scrollable stdout instead. It is a local flag per subcommand (not persistent
// on the parent) because this project's kubectl-style help template renders
// only a command's local flags in its "Options:" section.
const (
	flagTUI     = "tui"
	flagTUIHelp = "Use a bubbletea interactive display (dashboard/pager/steps); default is plain, scrollable stdout"

	flagNoColor     = "no-color"
	flagNoColorHelp = "Disable colored output even when stdout is a terminal (use with less / redirection)"
)

// NewCmdPRD returns the "ai prd" parent command with all PRD subcommands
// registered underneath it.
//
// The parent itself is excluded from MCP tool registration via
// AnnotationMCPTool — only the leaf subcommands become tools.
func NewCmdPRD(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "prd [command]",
		Short: "Manage Product Requirements Documents for AI-driven development",
		Long: `Manage Product Requirements Documents (PRDs) for AI-driven development.

Subcommands under "ai prd" are exposed as MCP tools, enabling AI coding
assistants to read story status, track progress, persist learnings, and
drive structured PRD-based development workflows.

The "prd run" command provides fully autonomous execution via a Ralph Loop:
each story is implemented by a fresh Claude Code agent session with automatic
retry, watchdog timeout, and breakpoint resume.`,
		Annotations: map[string]string{
			cobrax.AnnotationMCPTool: "false",
		},
		Run: func(cmd *cobra.Command, args []string) {
			_ = cmd.Help()
		},
	}

	cmd.AddCommand(
		NewCmdStatus(f, ioStreams),
		NewCmdProgress(f, ioStreams),
		NewCmdNew(f, ioStreams),
		NewCmdNext(f, ioStreams),
		NewCmdDone(f, ioStreams),
		NewCmdStep(f, ioStreams),
		NewCmdInit(f, ioStreams),
		NewCmdVerify(f, ioStreams),
		NewCmdReview(f, ioStreams),
		NewCmdRetry(f, ioStreams),
		NewCmdReport(f, ioStreams),
		NewCmdRun(f, ioStreams),
		NewCmdTranslate(f, ioStreams),
	)

	return cmd
}
