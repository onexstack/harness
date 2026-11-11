// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"github.com/spf13/cobra"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

const startLong = `Start OneX services and wait until each is really serving.

This command does not stay. What it leaves behind is nobody's: nothing brings a
service back when it exits, and nothing takes down one that stops answering.
That is the whole difference between this and "up", which stays in the
foreground and supervises — and it is the difference that decides which of the
two to reach for:

                      nothing stopped first   stopped first
  nobody watching     start                   start --restart
  something watching  up                      (up's own restart policy)

A run that leaves services unsupervised says so when it returns.

With no names, every catalogued service is started. Naming services limits the
set to those. A service already running from the current binary is left alone;
one running an older build — or a copy from another checkout — is replaced,
which is what makes "rebuild then bring up" one command.

--restart stops the selection first and starts it again, which is what this
command used to be unable to do without a second verb. Everything is stopped
before anything is started, ox-jobserver first on the way down (its lease window
should open as early as possible) and last on the way up (its wait should not
delay a service that is ready to serve).

--force applies to that stop half: every process holding the service's port is
signalled, whether this command can account for it or not, and the grace period
is cut to 3s. It is how a service whose port was taken over by something else — a
stray copy of the binary, a leftover listener — is brought back. As in "stop",
harness itself and the process that started it are still never signalled, and
--force without --restart is refused rather than implied: "make sure this is up"
must not quietly become "kill whatever is holding the port".

"Up" means more than "the process exists": the port must answer GET /healthz
with 200 (or, for the payment fixture that has no health endpoint, be
listening), and the process holding the port must be the binary this command
would have started. ox-jobserver is stricter still — its /healthz answers before
it holds its lease, so it counts as started only once its log says
"Successfully started watch server".

Services are started in the catalog order with ox-jobserver last, because its
start may have to wait out a lock lease and a wait should not sit in front of a
service that is ready to serve.

Starting one service on its own assumes what it talks to at startup is up: iam
serves the JWKS the other apiservers fetch before they listen, so starting
market on a machine where iam is down fails with a connection refused from
:8180 in the log. Start both, or start with no names.

This call blocks until every named service is healthy or its budget expires
(45s, 70s for ox-jobserver).`

const startExample = `  # Everything
  harness compose start

  # Two of them
  harness compose start iam agent

  # Rebuild first, then start
  harness compose start --build agent

  # Stop them first, then start them again
  harness compose start --restart agent

  # Rebuild, then replace what is already running
  harness compose start --restart --build agent

  # Bring one back even though something else holds its port
  harness compose start --restart --force agent

  # Say what would happen, without launching anything
  harness compose start iam --dry-run

  # Every namespace this machine has registered
  harness compose start -a

  # And to keep them up rather than start them once
  harness compose up`

// restartUsage is start's --restart. It is worded for the verb it is on rather
// than for the retirement of the old one, so somebody who never saw `compose
// restart` reads the same thing as somebody who typed it for a year.
const restartUsage = "Stop the selected services first, then start them"

func newCmdStart(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "start [service...]",
		Short:        "Start OneX services and wait until they are serving",
		Long:         startLong,
		Example:      startExample,
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		Annotations:  verbAnnotations("Start OneX services"),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			// --restart makes this the action the retired `restart` verb was,
			// which is why every path after here — the build-then-start
			// composition, the summary wording, the ownership note — is the one
			// that already existed rather than a second copy of it.
			action := svc.ActionStart
			if o.RestartMode {
				action = svc.ActionRestart
			}
			return run(cmd, o, action)
		},
	}
	addServiceConfigFlag(cmd, o)
	addOutputFlag(cmd, o)
	cmd.Flags().BoolVar(&o.BuildMode, "build", false, buildUsage)
	cmd.Flags().BoolVar(&o.RestartMode, "restart", false, restartUsage)
	addDryRunFlag(cmd, o)
	addAllowEnvCmdsFlag(cmd, o)
	cmd.Flags().BoolVar(&o.Force, "force", false, forceUsage)
	return cmd
}
