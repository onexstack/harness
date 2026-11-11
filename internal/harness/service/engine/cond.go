// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import "code.feizaonet.com/ai/harness/internal/harness/service"

// Target is what something waiting on a process needs to know about it.
//
// It is a value rather than a pointer into the engine's own bookkeeping on
// purpose: a waiter is deciding whether it may proceed, and a decision made
// over a snapshot cannot change under it.
type Target struct {
	Name  string
	State State
	// Ready is the readiness verdict, kept apart from State because a process
	// can be Running and not ready — the state says it is alive, the flag says
	// it is answering.
	Ready bool
	// LogSeen reports that the process's output has contained the line its
	// `ready_log_line` names.
	LogSeen bool
}

// Satisfied reports whether a dependency condition holds.
//
// The five conditions are the whole vocabulary, and each is a question about a
// process that a process can answer: nothing here asks about two dependents at
// once, or about the order a project is in, because those are properties of the
// graph rather than of a member of it.
func Satisfied(cond string, t Target) bool {
	switch cond {
	case service.CondStarted:
		return t.State.Started()
	case service.CondCompleted:
		// Skipped is not completed: it never ran, and a dependency waiting for
		// a migration to finish has not had one.
		return t.State == StateCompleted || t.State == StateError
	case service.CondCompletedSuccessfully:
		return t.State == StateCompleted
	case service.CondHealthy:
		return t.State == StateRunning && t.Ready
	case service.CondLogReady:
		return t.LogSeen
	default:
		// Validation rejects an unknown condition, so this is a catalog built
		// without validation. Waiting forever would be worse than proceeding:
		// the process it names may be perfectly fine.
		return true
	}
}

// Impossible reports whether a condition can no longer become true, so a waiter
// can say why it gave up instead of waiting out its budget.
//
// Without this, a dependency that failed makes every waiter spend its whole
// timeout discovering the same thing, and the run takes minutes to report a
// failure that was decided in the first second.
func Impossible(cond string, t Target) bool {
	if Satisfied(cond, t) {
		return false
	}
	switch t.State {
	case StateSkipped, StateError, StateStopped:
		return true
	}
	return false
}
