// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"github.com/spf13/cobra"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

const stopLong = `Stop OneX services.

Each service is stopped as a whole: it was launched in its own session, so
SIGTERM goes to its entire process group and everything it forked goes with it.
SIGTERM is given its grace period (20s, 30s for ox-jobserver) before SIGKILL is
used.

A copy of the same binary that this command did not launch — one started by
hand, or by an older script — is also stopped, because it holds the same port
and would otherwise be mistaken for the service. A process that is NOT this
service's binary is reported and left alone; this command stops OneX services,
not whatever else happens to be running.

--force lifts exactly that last restriction. The port is the service's
interface, and something else holding it is the failure worth ending, so every
process listening on it is signalled whether this command can account for it or
not. The grace period is cut from 20s to 3s, because a process that has taken a
port this command owns is not owed a longer goodbye. Two things --force still
will not do: it never signals harness itself or the process that started it, and
it does not report success unless the port actually came free.

ox-jobserver is special: SIGKILL skips the release of its public.locks lease, so
a replacement starting within the lock timeout would come up answering /healthz
while running no watcher. When it has to be killed, that is recorded, and the
next start waits the lease window out before launching.

Stopping a service that is not running is a no-op, not an error.`

const stopExample = `  # Everything
  harness compose stop

  # Two of them
  harness compose down iam content

  # Say what would be killed, and kill nothing
  harness compose down iam --dry-run

  # Take the port back from whatever holds it, this command's binary or not
  harness compose down agent --force

  # Anything called agent, whichever checkout started it
  harness compose stop -a agent`

func newCmdStop(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "stop [service...]",
		Aliases:      []string{"down"},
		Short:        "Stop OneX services",
		Long:         stopLong,
		Example:      stopExample,
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		Annotations:  verbAnnotations("Stop OneX services"),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			return run(cmd, o, svc.ActionStop)
		},
	}
	addServiceConfigFlag(cmd, o)
	addOutputFlag(cmd, o)
	addDryRunFlag(cmd, o)
	cmd.Flags().BoolVar(&o.Force, "force", false, forceUsage)
	return cmd
}
