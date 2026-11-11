// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package agent exposes OneX's own assistant from the terminal.
//
// # What this is, and what it is not
//
// `harness code`, `prd` and `review` run a *local* agent — they spawn `claude` and
// work on the machine in front of them. This command is the other thing: it holds
// a conversation with OneX's assistant, which answers from the knowledge bases
// the caller has access to and charges the caller's allowance for it.
//
// The distinction is why it needs a credential and they do not. Everything here
// goes through the platform: the session, the run, and the quota it spends.
package agent

import (
	"context"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	"code.feizaonet.com/ai/harness/internal/harness/chat/tui"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

// NewCmdAgent returns the `agent` command group.
func NewCmdAgent(f cmdutil.Factory, streams genericiooptions.IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Talk to OneX's own assistant from the terminal",
		Long: `Talk to OneX's own assistant from the terminal.

Unlike ` + "`harness code`" + `, which runs a local agent on this machine, this asks the
platform. The answer comes from the knowledge bases the credential's account has
access to, and the run is charged to that account's allowance — so this is the
one asynchronous command here whose cost the platform can see.

It needs a OneX credential; see ` + "`harness auth login`" + `. The access key must be
one whose owner is a member, because using an access key is a member feature on
this platform.

With no subcommand it opens an interactive chat: one session for the whole
conversation, so follow-up questions keep their context. ` + "`agent ask`" + ` sends a
single question and exits.`,
		Example: `  # Interactive: one session, many turns
  harness agent

  # One question, one session, streamed to the terminal
  harness agent ask "这门课的第三章讲了什么"

  # A longer question from a file
  harness agent ask --file question.md`,
		Args:              cobra.NoArgs,
		DisableAutoGenTag: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			// A TUI needs a terminal to draw on and one to type into. Piped
			// input is a script, and `agent ask` is the command for that.
			if !interactive(streams) {
				return cmd.Help()
			}

			session := f.Session()
			defer session.Close()
			if _, err := session.RequireCredential(); err != nil {
				return err
			}
			client, err := session.Client()
			if err != nil {
				return describeFailure(err)
			}

			// Created here rather than inside the TUI so a credential or platform
			// failure is an ordinary command error, with the same instructions
			// `agent ask` gives, instead of a flash of alternate screen and an
			// error nobody can scroll to.
			ctx, cancel := context.WithTimeout(cmd.Context(), auth.DefaultTimeout)
			defer cancel()
			sessionID, err := client.CreateSession(ctx)
			if err != nil {
				return describeFailure(err)
			}

			return tui.RunPlatformAgent(client, sessionID, streams)
		},
	}

	cmd.AddCommand(NewCmdAsk(f, streams))
	return cmd
}

// interactive reports whether both ends of the command are terminals. A TUI
// needs them; without them the honest answer is the help text, and `agent ask`
// is the command for scripts.
func interactive(streams genericiooptions.IOStreams) bool {
	return isTerminal(streams.In) && isTerminal(streams.Out)
}

func isTerminal(v any) bool {
	f, ok := v.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
