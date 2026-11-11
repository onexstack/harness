// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"fmt"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
)

// Decision is what to do about an exit.
type Decision struct {
	// Restart asks for another attempt.
	Restart bool
	// Shutdown asks for the whole project to be taken down. Only
	// exit_on_failure asks for it.
	Shutdown bool
	// Reason explains the decision, and is shown whether or not it was to
	// restart: "restarting, exit 2 after 46s" and "not restarting, restart is
	// off" answer different questions a reader has either way.
	Reason string
}

// Decide applies a restart policy to an exit.
//
// restarts is how many consecutive attempts have already been made, so the
// budget is spent when it reaches maxRestarts; a maxRestarts of zero means no
// budget at all rather than none left. uptime is how long the attempt lasted,
// and successWindow is how long it has to last to count as recovered.
//
// # Why the count is consecutive and not total
//
// A service that has restarted once a day for a week is working. One that has
// restarted five times in a minute is not, and that is the only shape of
// failure a budget can usefully describe — so an attempt that stays up past
// successWindow clears the count, and the next failure starts again from zero.
func Decide(policy string, exit Exit, restarts, maxRestarts int, uptime, successWindow time.Duration) Decision {
	if successWindow > 0 && uptime >= successWindow {
		restarts = 0
	}

	switch policy {
	case service.RestartNo, "":
		return Decision{Reason: "restart is off"}

	case service.RestartAlways:
		// Falls through to the budget below: it restarts whatever happened.

	case service.RestartOnFailure:
		if !exit.Failed() {
			return Decision{Reason: "it succeeded"}
		}

	case service.RestartExitOnFailure:
		if !exit.Failed() {
			return Decision{Reason: "it succeeded"}
		}
		if exhausted(restarts, maxRestarts) {
			return Decision{
				Shutdown: true,
				Reason:   fmt.Sprintf("it failed %d times without staying up", restarts+1),
			}
		}

	default:
		// Validation rejects this, so reaching it means the catalog was built
		// without validation. Not restarting is the safe half of a policy
		// nobody understands.
		return Decision{Reason: fmt.Sprintf("unknown restart policy %q", policy)}
	}

	if exhausted(restarts, maxRestarts) {
		return Decision{Reason: fmt.Sprintf("it restarted %d times without staying up", restarts)}
	}
	return Decision{Restart: true, Reason: describeRestart(exit, uptime)}
}

func exhausted(restarts, maxRestarts int) bool {
	return maxRestarts > 0 && restarts >= maxRestarts
}

// describeRestart says what happened and what is about to, in one line, because
// a reader looking at a restarting service is asking exactly that.
func describeRestart(exit Exit, uptime time.Duration) string {
	if uptime < time.Second {
		return exit.String() + " immediately"
	}
	return fmt.Sprintf("%s after %s", exit, uptime.Round(time.Second))
}
