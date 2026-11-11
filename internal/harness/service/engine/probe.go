// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
)

// verdict is what a probe has concluded so far.
type verdict int

const (
	// verdictPending means neither threshold has been reached yet.
	verdictPending verdict = iota
	// verdictHealthy means the success threshold has been reached.
	verdictHealthy
	// verdictUnhealthy means the failure threshold has been reached.
	verdictUnhealthy
)

// probeSchedule is one probe's timing and its run of consecutive results.
//
// # Why the thresholds are counted rather than acted on immediately
//
// A single failed check is usually a service that is busy, and a single
// successful one is usually a service that is nearly up. Both thresholds exist
// so that the answer is about a run of observations rather than about one
// unlucky moment — which is also why a success resets the failure run and the
// other way round: what matters is consecutive agreement, not a tally.
type probeSchedule struct {
	probe *service.Probe

	// next is when the next check is due. It is zero until the initial delay
	// has been scheduled.
	next time.Time

	fails int
	okays int
}

func newProbeSchedule(p *service.Probe) *probeSchedule {
	return &probeSchedule{probe: p}
}

// start schedules the first check, which is InitialDelaySeconds away.
func (s *probeSchedule) start(now time.Time) {
	s.next = now.Add(time.Duration(orInt(s.probe.InitialDelaySeconds, 0)) * time.Second)
}

// restart re-arms after a process has been launched again: the delays begin
// from the beginning, because a new process is a new startup.
func (s *probeSchedule) restart(now time.Time) {
	s.fails = 0
	s.okays = 0
	s.start(now)
}

// due reports whether a check is owed now, and when the next one falls after
// it.
func (s *probeSchedule) due(now time.Time) bool {
	return !now.Before(s.next)
}

// advance schedules the next check one period on.
func (s *probeSchedule) advance(now time.Time) {
	s.next = now.Add(time.Duration(orInt(s.probe.PeriodSeconds, 10)) * time.Second)
}

// observe folds one result in and reports what the probe now concludes.
func (s *probeSchedule) observe(ok bool) verdict {
	if ok {
		s.fails = 0
		s.okays++
		if s.okays >= orInt(s.probe.SuccessThreshold, 1) {
			return verdictHealthy
		}
		return verdictPending
	}
	s.okays = 0
	s.fails++
	if s.fails >= orInt(s.probe.FailureThreshold, 1) {
		return verdictUnhealthy
	}
	return verdictPending
}

func orInt(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}
