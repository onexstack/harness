// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"fmt"
	"time"

	"github.com/robfig/cron/v3"

	"code.feizaonet.com/ai/harness/internal/harness/service"
)

// schedule is when a scheduled process next runs.
//
// It is a next-time and not a timer, because the supervisor already wakes up
// every tick: a second timer per process would be a second thing to stop, a
// second thing to leak, and a second mechanism for "is it time yet". Asking a
// parsed expression whether it is time costs nothing at that rate.
type schedule struct {
	spec cron.Schedule
	next time.Time
	// runOnStart fires the first run rather than arming it, for a job whose
	// point is "and also when the machine comes up".
	runOnStart bool
	// started is whether the first due() has happened.
	started bool
}

// newSchedule parses a process's schedule, or returns nil when it has none.
func newSchedule(s *service.ScheduleSpec) (*schedule, error) {
	if s == nil {
		return nil, nil
	}
	spec := s.Cron
	if spec == "" {
		// An interval is a cron with one field, and this is how the cron parser
		// spells it. Translating here rather than teaching the schema two
		// syntaxes keeps "which one wins when both are written" from being a
		// question a reader has to answer — validation refuses both.
		spec = "@every " + s.Interval
	}
	if s.Timezone != "" {
		// A zone the cron parser understands, and only for a cron expression: a
		// prefix rather than a translated location, because the zone also
		// decides when the clocks change. An interval needs none of that, and
		// validation refuses the pair.
		spec = "CRON_TZ=" + s.Timezone + " " + spec
	}
	parsed, err := cron.ParseStandard(spec)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", service.ErrBadCatalog, err)
	}
	return &schedule{spec: parsed, runOnStart: s.RunOnStart}, nil
}

// due reports whether a run is owed, and moves the next one on.
//
// The first call arms rather than fires: a process that has just been supervised
// should wait for its next scheduled time, not run because the supervisor
// happened to start — unless it asked for run_on_start, which is that sentence
// with the opposite answer.
func (s *schedule) due(now time.Time) bool {
	first := !s.started
	s.started = true

	if s.next.IsZero() {
		s.next = s.spec.Next(now)
		return first && s.runOnStart
	}
	if now.Before(s.next) {
		return false
	}
	// Next(now) rather than Next(s.next): a machine that was asleep through
	// three runs owes one, not three.
	s.next = s.spec.Next(now)
	return true
}

// nextRun is when the next run falls, for a board to show.
func (s *schedule) nextRun() time.Time { return s.next }
