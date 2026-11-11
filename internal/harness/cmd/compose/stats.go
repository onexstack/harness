// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/process"

	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
)

// statsEvery is how often the totals are sampled.
//
// Two seconds, and deliberately not the board's tick. The rows are a snapshot
// the supervisor already holds and cost nothing to draw; a total is a
// conversation with the operating system about every pid — and doing that five
// times a second to move a number nobody is reading that closely would be the
// supervisor's own load showing up as the thing being measured.
const statsEvery = 2 * time.Second

// statsSampler keeps the board's totals: how many processes there are, and what
// they are costing.
//
// # Why it samples rather than measures once
//
// CPU is a rate. A process's cumulative ticks divided by its uptime is an
// average since it started, which for a service that did all its work at startup
// is a number that never changes again — true, and useless. So the previous
// sample is kept and the difference over the interval is what is reported.
type statsSampler struct {
	// cos is every checkout this run supervises. The totals are the whole run's
	// — one line for the project the reader is looking at, whatever number of
	// checkouts it turned out to be made of.
	cos []*checkout

	stopOnce sync.Once
	cancel   context.CancelFunc
}

func newStatsSampler(cos []*checkout) *statsSampler {
	return &statsSampler{cos: cos}
}

// start begins sampling, and returns the function that stops it.
func (s *statsSampler) start(ctx context.Context, send func(tui.BoardMessage)) func() {
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel

	go func() {
		t := time.NewTicker(statsEvery)
		defer t.Stop()

		prev := map[int32]float64{}
		prevAt := time.Now()
		sample := func() {
			now := time.Now()
			interval := now.Sub(prevAt).Seconds()
			text, cpu := s.measure(prev, interval)
			prev, prevAt = cpu, now
			send(tui.BoardMessage{Kind: "stats", Line: text})
		}
		sample() // a board that waits two seconds for its first number looks broken
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				sample()
			}
		}
	}()
	return s.stop
}

func (s *statsSampler) stop() {
	s.stopOnce.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
	})
}

// measure reads every checkout this run supervises and totals them into one
// line.
func (s *statsSampler) measure(prev map[int32]float64, interval float64) (string, map[int32]float64) {
	var states []engine.ProcessState
	for _, co := range s.cos {
		states = append(states, co.eng.Snapshot()...)
	}
	return totals(states, prev, interval)
}

// totals is the line and the CPU times, from the processes of however many
// checkouts. A run of one is the same arithmetic on one checkout's processes.
func totals(states []engine.ProcessState, prev map[int32]float64, interval float64) (string, map[int32]float64) {
	running, paused := 0, 0
	for _, st := range states {
		switch {
		case st.Paused:
			paused++
		case st.State == engine.StateRunning:
			running++
		}
	}

	var rss uint64
	var cpuSeconds float64
	now := make(map[int32]float64, len(states))
	// seen is for the one process two checkouts can name: two registry entries
	// for the same directory are two namespaces and one set of pids, and a
	// total that counted them twice would report a machine with twice the
	// memory somebody has.
	seen := make(map[int32]bool, len(states))
	for _, st := range states {
		if st.PID <= 0 || seen[int32(st.PID)] {
			continue
		}
		seen[int32(st.PID)] = true
		p, err := process.NewProcess(int32(st.PID))
		if err != nil {
			// Gone between the snapshot and the reading, which is ordinary: a
			// service restarting does it several times a minute.
			continue
		}
		if mem, err := p.MemoryInfo(); err == nil && mem != nil {
			rss += mem.RSS
		}
		times, err := p.Times()
		if err != nil {
			continue
		}
		total := times.User + times.System
		now[int32(st.PID)] = total
		// A pid with no previous reading is one that has just started, and its
		// whole life is not this interval. Reporting it as this interval's CPU
		// would show a spike every time anything restarted.
		if before, ok := prev[int32(st.PID)]; ok && interval > 0 {
			if delta := total - before; delta > 0 {
				cpuSeconds += delta
			}
		}
	}

	parts := fmt.Sprintf("%d/%d running", running, len(states))
	if paused > 0 {
		parts += fmt.Sprintf(" · %d paused", paused)
	}
	parts += " · " + humanBytes(rss)
	if interval > 0 && len(now) > 0 {
		parts += fmt.Sprintf(" · %.0f%% cpu", cpuSeconds/interval*100)
	}
	return parts, now
}

// humanBytes renders a byte count the way a person reads one.
func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	for _, suffix := range []string{"KiB", "MiB", "GiB", "TiB"} {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.0f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%.0f PiB", value/unit)
}
