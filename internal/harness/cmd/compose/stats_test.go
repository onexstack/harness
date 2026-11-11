// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"os"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
)

// TestTheTotalsAreTheWholeRun is what a reader of the line is owed: one number
// for the project they are looking at, whatever number of checkouts it turned
// out to be made of. It is the count of what is running that cannot be summed
// any other way — the rows are one list, and the title is where the split goes.
func TestTheTotalsAreTheWholeRun(t *testing.T) {
	states := []engine.ProcessState{
		// one checkout
		{Name: "agent", State: engine.StateRunning, Ready: true, PID: 41},
		{Name: "chat", State: engine.StateError},
		// and another
		{Name: "agent", State: engine.StateRunning, Ready: true, PID: 42},
		{Name: "web", State: engine.StateRunning, Paused: true, PID: 43},
	}

	line, _ := totals(states, map[int32]float64{}, 0)
	// Four processes, two of them serving: a paused one is not one of them —
	// it holds what it holds and is simply not being run.
	if !strings.HasPrefix(line, "2/4 running · 1 paused") {
		t.Errorf("totals = %q, want two of four running and one paused", line)
	}
}

// TestAProcessTwoCheckoutsBothNameIsCountedOnce: two registry entries for the
// same directory are two namespaces and one set of pids, and a total that
// counted them twice would report a machine with twice the memory somebody has.
func TestAProcessTwoCheckoutsBothNameIsCountedOnce(t *testing.T) {
	// This process's own pid, so that the reading itself works: what is being
	// counted is the number of reads, not what they said.
	pid := os.Getpid()
	same := []engine.ProcessState{
		{Name: "agent", State: engine.StateRunning, Ready: true, PID: pid},
		{Name: "agent", State: engine.StateRunning, Ready: true, PID: pid},
	}

	line, cpu := totals(same, map[int32]float64{}, 0)
	if !strings.HasPrefix(line, "2/2 running") {
		t.Errorf("totals = %q, want both rows counted as processes", line)
	}
	if len(cpu) != 1 {
		t.Errorf("the pid was read %d times, want once", len(cpu))
	}
}
