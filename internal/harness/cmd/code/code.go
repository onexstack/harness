// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package code provides the `harness code` command, which launches a Claude Code
// agent session. Three backends are available:
//
//   - default: drive the agent through @anthropic-ai/claude-agent-sdk and render
//     the stream with an interactive TUI (Plan B — integrated).
//   - --native: exec the real `claude` binary and hand it your terminal verbatim
//     (Plan A — full-fidelity passthrough).
//   - --stream: drive the agent with harness's own runtime
//     (pkg/agentcli) — harness decodes the stream, renders it, and
//     answers the agent's permission requests (Plan C — supervised).
package code

import (
	"bufio"
	"time"

	"github.com/feizaonet/cobrax"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/chat/tui"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"github.com/onexstack/onexai/pkg/agentcli"
)

var codeExample = templates.Examples(`
		# Integrated agent session (Agent SDK backend; harness renders output)
		harness code

		# Full-fidelity passthrough to the native claude binary
		harness code --native

		# Pass extra flags through to claude (native mode)
		harness code --native -- --resume <session-id>

		# Supervised session: harness renders the stream and asks you to approve
		# each tool the agent wants to run
		harness code --stream "explain this repository's layout"

		# Continue a previous supervised session
		harness code --stream --resume <session-id> "now the tests"`)

// Options holds the flags for the `harness code` command.
type Options struct {
	// Native selects the passthrough backend. When true, run the native claude
	// binary (Plan A); when false (default), drive the agent via the Agent SDK
	// and render the stream with harness (Plan B).
	Native bool
	// Stream selects the supervised backend: harness runs the agent through
	// pkg/agentcli and answers its permission requests. It takes
	// precedence over Native.
	Stream bool

	// Resume continues a previous session by its ID (the one printed at the end
	// of a supervised run).
	Resume string
	// Model overrides the model the agent uses.
	Model string
	// PermissionMode is agentcli.PermissionStdio (the default: ask) or
	// agentcli.PermissionSkip (never ask).
	PermissionMode string
	// WorkDir is the directory the agent runs in. Empty means the current one.
	WorkDir string
	// Timeout bounds one run.
	Timeout time.Duration
	// LogPath, when set, receives the raw stream-json transcript.
	LogPath string
	// AllowedTools and DisallowedTools narrow what the agent may run at all.
	AllowedTools    []string
	DisallowedTools []string

	// stdin and allowAll are runtime state for the supervised backend. Only
	// answerPermission touches allowAll, and only from the goroutine that drains
	// events, so neither needs a lock.
	stdin    *bufio.Reader
	allowAll map[string]bool

	genericiooptions.IOStreams
}

// NewCmdCode returns the `code` command.
func NewCmdCode(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &Options{IOStreams: ioStreams}

	cmd := &cobra.Command{
		Use:   "code [flags] [-- args for claude]",
		Short: "Launch a Claude Code agent session",
		Long: `Launch a Claude Code agent session.

By default harness drives the agent through @anthropic-ai/claude-agent-sdk and
renders the stream itself (integrated mode). Pass --native to instead exec the
real "claude" binary and hand it your terminal verbatim (full-fidelity mode), or
--stream to have harness run the agent and ask you to approve each tool it wants
to use (supervised mode).
`,
		Example: codeExample,
		Args:    cobra.ArbitraryArgs,
		Annotations: map[string]string{
			// Excluded from MCP: every backend here runs to completion and owns the
			// terminal — the supervised one even waits on a human to approve tool
			// calls. Invoked from a tool call it would block the MCP client with no
			// one able to answer. It is meant to be run by a person from the CLI.
			cobrax.AnnotationMCPTool: "false",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case o.Stream:
				prompt, err := promptFromArgs(args)
				if err != nil {
					return err
				}
				ctx, stop := interruptible(cmd.Context())
				defer stop()
				return o.runStream(ctx, prompt)
			case o.Native:
				return o.runNative(args)
			default:
				return tui.RunAgent()
			}
		},
		DisableFlagsInUseLine: true,
	}

	flags := cmd.Flags()
	flags.BoolVar(&o.Native, "native", o.Native,
		"Run the native claude binary in the terminal (full-fidelity) instead of the integrated Agent SDK backend")
	flags.BoolVar(&o.Stream, "stream", o.Stream,
		"Run the agent through harness and approve each tool it wants to use (supervised)")
	flags.StringVar(&o.Resume, "resume", o.Resume,
		"Resume a previous session by its ID (supervised mode)")
	flags.StringVar(&o.Model, "model", o.Model,
		"Model to run the agent with (supervised mode)")
	flags.StringVar(&o.PermissionMode, "permission-mode", agentcli.PermissionStdio,
		"How to handle tool approvals: stdio (ask on the terminal) or skip (never ask)")
	flags.StringVar(&o.WorkDir, "workdir", o.WorkDir,
		"Directory the agent runs in (supervised mode; default: the current directory)")
	flags.DurationVar(&o.Timeout, "timeout", defaultTimeout,
		"How long one supervised run may take")
	flags.StringVar(&o.LogPath, "log", o.LogPath,
		"Write the raw stream-json transcript to this file (supervised mode)")
	flags.StringSliceVar(&o.AllowedTools, "allowed-tools", o.AllowedTools,
		"Restrict the agent to these tools (supervised mode)")
	flags.StringSliceVar(&o.DisallowedTools, "disallowed-tools", o.DisallowedTools,
		"Forbid these tools outright (supervised mode)")

	return cmd
}
