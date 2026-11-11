// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package auth implements `harness auth`, the commands that establish and report
// the CLI's identity against the OneX platform.
//
// # Why the CLI has these at all
//
// every other command that reaches OneX needs a credential, and there is one way
// to get one: an access key pair created in the console's 「密钥管理」 (Key
// Management). It is
// configured with flags or environment variables and has a lifecycle — a token
// expires, a key can be disabled. These commands exist so that "am I logged in,
// as whom, and until when" is a question the CLI can answer without a failed
// request.
//
// # What they do not do
//
// They do not create access keys. Those are minted in the console, because
// creating one is a membership-gated operation on the platform and because the
// secret is shown exactly once — a ceremony that needs a page, not a flag.
package auth

import (
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

// NewCmdAuth returns the `auth` command group.
func NewCmdAuth(f cmdutil.Factory, streams genericiooptions.IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage the OneX credentials this CLI presents",
		Long: `Manage the OneX credentials this CLI presents.

The only credential is an access key pair, created in the console under
「密钥管理」 and supplied as --user.access-key / --user.secret-key (or
HARNESS_USER_ACCESS_KEY / HARNESS_USER_SECRET_KEY). The CLI exchanges it for a
short-lived token bound to a key on this machine, so a copied token is useless on
its own.

The address of the platform has a default; --gateway.address and
HARNESS_GATEWAY_ADDRESS point at another deployment.`,
		Example: `  # Verify the configured key pair and cache a machine token
  harness auth login

  # What am I, and how much allowance is left
  harness auth status

  # Clear this machine's cached token (and optionally its client key)
  harness auth logout`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
		DisableAutoGenTag: true,
	}

	cmd.AddCommand(NewCmdLogin(f, streams))
	cmd.AddCommand(NewCmdLogout(f, streams))
	cmd.AddCommand(NewCmdStatus(f, streams))
	cmd.AddCommand(NewCmdWhoami(f, streams))

	// This group is deliberately not exposed as MCP tools.
	//
	// `harness mcp` turns the command tree into tools a model can call, and these
	// are the commands that *change* which identity the CLI presents and report
	// the account behind it. A tool that can log the user out, or sign in as
	// somebody else, has no business being reachable by a model that was asked a
	// question about a course. The exclusion is applied in cmd/mcp by command
	// path — see the note there.
	return cmd
}
