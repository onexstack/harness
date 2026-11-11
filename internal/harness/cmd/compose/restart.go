// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"github.com/spf13/cobra"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

// restartLong is what a reader gets when they type the word they have typed for
// a year. It is short on purpose: the command still works, the page they should
// read is start's, and a long explanation here would be a second copy of that
// one to keep in step.
const restartLong = `Stop, then start, the named OneX services. This is what "compose start
--restart" does — the word is retired rather than removed.

It was never a third thing. start already answers "does anything watch them when
this returns?" with "no"; a restart is that, with the stop half switched on. The
two answers were one verb apart, and reading restart as a sibling of up is how a
supervised stack gets quietly left unsupervised.

See "harness compose start" for --restart, --build and --force in full.`

const restartExample = `  # Everything
  harness compose start --restart

  # Two of them
  harness compose start --restart iam content

  # Rebuild, then restart
  harness compose start --restart --build iam

  # Bring one back even though something else holds its port
  harness compose start --restart --force agent

  # Everything, in every namespace this machine has registered
  harness compose start --restart -a`

func newCmdRestart(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "restart [service...]",
		Aliases:      []string{"rs"},
		Short:        "Stop then start OneX services (retired: use \"start --restart\")",
		Long:         restartLong,
		Example:      restartExample,
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		Annotations:  verbAnnotations("Restart OneX services"),
		// Deprecated and Hidden say the same thing to two different readers: the
		// first prints a line when the command is used, so a person typing `rs`
		// out of habit is told where the verb went; the second keeps it out of
		// help, so nobody learns it in the first place. Both, or the word either
		// disappears for people who need it or stays in the list it was retired
		// from.
		Deprecated: "use \"harness compose start --restart\"",
		Hidden:     true,
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			// The retired spelling sets what the new one sets: this path is the
			// same start the flag produces, so there is only ever one
			// implementation of "stop, then start" to keep correct.
			o.RestartMode = true
			return run(cmd, o, svc.ActionRestart)
		},
	}
	addServiceConfigFlag(cmd, o)
	addOutputFlag(cmd, o)
	cmd.Flags().BoolVar(&o.BuildMode, "build", false, buildUsage)
	addDryRunFlag(cmd, o)
	addAllowEnvCmdsFlag(cmd, o)
	cmd.Flags().BoolVar(&o.Force, "force", false, forceUsage)
	return cmd
}
