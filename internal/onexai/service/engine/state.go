// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

// State is where a process is in its life.
//
// # Why these ten and not the dozen a supervisor usually has
//
// Three states a comparable supervisor carries are missing on purpose, because
// each of them is a fact about something other than a lifecycle:
//
//   - a "disabled" marker is configuration. A process that is not wanted is not
//     a process in a state, it is one that was not selected.
//   - "foreground" describes where the output goes, which is a view.
//   - "launched but not yet ready" would fold readiness into the state, and this
//     package keeps readiness in a field of its own (`Ready`) for the same
//     reason the CLI already keeps "the process is alive" apart from "the port
//     is ours": they answer different questions, and one enum would have to
//     invent a word for every combination of them.
//
// One is added that the same supervisor does not have: Stopped. Without it,
// "has never run" and "ran and exited cleanly" share a word, and the STATE
// column cannot tell a service that was never started from one that finished.
type State string

const (
	// StateStopped is the state of a process that is not running and is not
	// going to start by itself.
	StateStopped State = "Stopped"
	// StatePending is a process that is wanted up and is waiting for whatever
	// it declared it depends on.
	StatePending State = "Pending"
	// StateLaunching is a process that has been started and is not yet ready.
	StateLaunching State = "Launching"
	// StateRunning is a process that has been started, and — if it declared a
	// readiness signal — passed it.
	StateRunning State = "Running"
	// StateRestarting is a process that exited and is waiting out its backoff.
	StateRestarting State = "Restarting"
	// StateTerminating is a process that has been signalled and has not yet
	// gone away.
	StateTerminating State = "Terminating"
	// StateCompleted is a process that exited successfully and is not going to
	// be restarted.
	StateCompleted State = "Completed"
	// StateSkipped is a process that never started because something it
	// depended on did not become ready.
	StateSkipped State = "Skipped"
	// StateError is a process that failed: it could not be started, it exited
	// unsuccessfully and is not being restarted, or it exhausted its restarts.
	StateError State = "Error"
	// StateScheduled is a process waiting for its next scheduled run.
	StateScheduled State = "Scheduled"
)

// transitions is the whole state machine, written once.
//
// It is a table rather than a set of conditions inside the code that performs
// the changes, because a supervisor's bugs live in the moves nobody wrote down:
// a relaunch that races a stop is only visible when you can ask whether that
// move was ever allowed.
var transitions = map[State][]State{
	StateStopped:     {StatePending, StateScheduled},
	StatePending:     {StateLaunching, StateSkipped, StateStopped, StateError},
	StateLaunching:   {StateRunning, StateError, StateTerminating, StateRestarting},
	StateRunning:     {StateTerminating, StateRestarting, StateCompleted, StateError, StateScheduled},
	StateRestarting:  {StatePending, StateStopped, StateError, StateCompleted},
	StateTerminating: {StateStopped, StateCompleted, StateError},
	StateCompleted:   {StatePending, StateStopped, StateScheduled},
	StateSkipped:     {StatePending, StateStopped, StateScheduled},
	StateError:       {StatePending, StateStopped, StateScheduled},
	StateScheduled:   {StatePending, StateStopped},
}

// CanTransit reports whether from may become to.
func CanTransit(from, to State) bool {
	if from == to {
		return true
	}
	for _, allowed := range transitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

// Terminal reports whether a state is one a process sits in rather than passes
// through, so a waiter knows there is nothing more to expect.
func (s State) Terminal() bool {
	switch s {
	case StateCompleted, StateSkipped, StateError, StateStopped:
		return true
	default:
		return false
	}
}

// Started reports whether the process has been launched at least once, which is
// the question `process_started` asks.
func (s State) Started() bool {
	switch s {
	case StateLaunching, StateRunning, StateTerminating, StateRestarting:
		return true
	default:
		return false
	}
}

// String makes the state printable, including in the message a YAML number
// would otherwise produce.
func (s State) String() string { return string(s) }
