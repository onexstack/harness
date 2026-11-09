// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"context"
)

// Restart is stop-then-start per service, in the order that keeps jobserver's
// lease from sitting in front of a service that is ready to serve.
//
// # Why the two halves are not interleaved
//
// The whole selection is stopped before any of it is started. Stopping is
// cheap and starting is not, and a service that comes up while the next one is
// going down would be talking to a moving target; the one service that must not
// be delayed, jobserver, is stopped first and started last, so its possible
// lease wait sits behind nothing.
//
// # Why the output is one line per service anyway
//
// The reports are held until the start half knows the outcome, then merged: a
// service that was taken down and put back up is one thing that happened, and
// "stopped pid 79268" followed by "started pid 81290" two seconds later is the
// same sentence split in two. What the reader is looking for is the service
// that did not come back.
func (r *Runtime) Restart(ctx context.Context, names []string) []Result {
	order := r.cfg.StopNames(names)
	r.fit(order)

	stopped := make(map[string]report, len(order))
	for _, name := range order {
		stopped[name] = r.stopOne(name)
	}

	out := make([]Result, 0, len(order))
	for _, name := range r.cfg.StartNames(names) {
		rep := mergeRestart(stopped[name], r.startOne(ctx, name))
		r.show(rep)
		out = append(out, rep.result)
	}
	return out
}

// mergeRestart folds the two halves into the one report a service gets.
//
// A failed stop is reported instead of the start that was going to fail behind
// it: the reason the port is still held is the useful sentence, and "port is
// already in use" is only its echo.
func mergeRestart(stop, start report) report {
	merged := start

	switch {
	case stop.planned || start.planned:
		merged.planned = true
		merged.reason = stop.reason
		if stop.reason == "" {
			merged.reason = start.reason
		}
		merged.result.Detail = merged.reason
		return merged

	case stop.reason != "":
		merged.reason = stop.reason
		merged.result.Failed = true
		merged.result.Summary = StateFailed
		merged.result.Detail = stop.result.Detail
		merged.result.Cause = stop.result.Cause
		merged.notes = append(stop.notes, merged.notes...)
		return merged

	default:
		merged.oldPid = stop.oldPid
		merged.stopped = stop.stopped
		merged.notes = append(stop.notes, merged.notes...)
		return merged
	}
}
