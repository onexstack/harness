// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"github.com/spf13/cobra"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

const buildLong = `Compile the local OneX service binaries.

Every selected service goes into ONE build invocation, because the Makefile
reads the clock once per run: a second invocation would stamp the second half of
the services with a different version than the first.

The build can take minutes — twelve Go binaries — and this call blocks until it
finishes. It writes only under the checkout's _output directory; it does not
touch a running service, so it is safe to run while everything is up.

Rebuilding and then putting the result live is one command, but it is spelled on
the verb that does the putting-live: "harness compose start --build" or "harness compose
restart --build". This verb stops at the compile. It has no flag that reaches a
lifecycle action, because one behaviour with two spellings is one behaviour that
drifts.

The target for each service is "build.<goos>_<goarch>.<binary>" unless the
catalog overrides it.`

const buildExample = `  # Everything
  harness compose build

  # Two of them
  harness compose b iam agent

  # Rebuild and put it live
  harness compose restart --build

  # Show the invocation without running it
  harness compose build --dry-run

  # Rebuild every registered namespace's binaries
  harness compose build -a`

func newCmdBuild(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "build [service...]",
		Aliases:      []string{"b"},
		Short:        "Build the local OneX service binaries",
		Long:         buildLong,
		Example:      buildExample,
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		Annotations:  verbAnnotations("Build OneX services"),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			return run(cmd, o, svc.ActionBuild)
		},
	}
	addServiceConfigFlag(cmd, o)
	addOutputFlag(cmd, o)
	addDryRunFlag(cmd, o)
	return cmd
}
