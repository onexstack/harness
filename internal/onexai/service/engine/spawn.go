// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"fmt"
	"syscall"
	"time"
)

// LaunchSpec is how to start one attempt at a process.
type LaunchSpec struct {
	BinPath string
	Args    []string
	Env     []string
	Dir     string
	LogPath string

	// Truncate replaces the log rather than appending to it.
	//
	// It is true for a first attempt and false for a restart, and the
	// difference is the whole of why a crash is diagnosable: the lines a
	// service wrote before it died are the only account of why it died, and a
	// supervisor that truncates on every attempt loses them at exactly the
	// moment they matter.
	Truncate bool

	// Banner is written to the log before the process starts, so that a file
	// being appended to records where one attempt ended and the next began.
	Banner string
}

// Exit is how an attempt ended.
type Exit struct {
	// Code is the process's exit status, or -1 when it was killed by a signal
	// or never ran.
	Code int
	// Signal is the signal that killed it, or 0.
	Signal syscall.Signal
	// Err is set when the attempt could not be observed to a conclusion — it
	// could not be started, or it was adopted and its end could not be
	// attributed to an exit status.
	Err error
	At  time.Time

	// Success records whether this exit counted as one.
	//
	// It is a field rather than a question asked of Code because the answer is
	// about the *process* — a catalog may name exit codes other than zero that
	// mean it worked — and not about the exit. Stamping it where the codes are
	// known means the restart decision, the readiness verdict and the display
	// cannot disagree about what happened, which they would if each of them
	// derived it.
	//
	// The zero value is "did not succeed", which is the right answer for every
	// Exit this package builds outside a process's own exit notice.
	Success bool
}

// Failed reports whether this exit counts against the process.
func (e Exit) Failed() bool { return !e.Success }

// Running is one attempt at a process, however it came to be running.
type Running interface {
	// Pid is the process's id, which is also its process group and session id:
	// every attempt is started with Setsid, so the three are the same number.
	Pid() int
	// Signal sends a signal to the whole process group.
	Signal(sig syscall.Signal) error
	// Wait blocks until the process is gone and reports how it went. It returns
	// the same answer to every caller and only ever observes the exit once.
	Wait() Exit
	// Alive reports whether it is still there.
	Alive() bool
}

// String renders an exit for a human, including the signal case, which a bare
// code cannot express.
//
// The signal's own name is used rather than a prefix and the name, because the
// names Go gives signals already say what happened: "killed by terminated" is
// one word too many, and the one it adds is the wrong one.
func (e Exit) String() string {
	switch {
	case e.Err != nil:
		return e.Err.Error()
	case e.Signal != 0:
		return e.Signal.String()
	default:
		return fmt.Sprintf("exit %d", e.Code)
	}
}

// adoptTick is how often an adopted process is looked for.
//
// Adopting is how a supervisor takes over a process it did not start — one left
// by an earlier run, or started by `compose start`. What it cannot do is learn why
// such a process ended: there is no wait status to read for a process that was
// not our child, so its Exit carries an error where a code would be.
const adoptTick = 250 * time.Millisecond
