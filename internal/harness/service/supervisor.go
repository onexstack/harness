// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

// SupervisedProcess is what a running supervisor knows about one process.
//
// It is a value rather than a pointer into the supervisor's own bookkeeping for
// the same reason Snapshot is: a reader deciding what to print should not be
// able to watch the thing under it change.
type SupervisedProcess struct {
	Name string `json:"name"`
	// State is the supervisor's own word for where the process is: one of
	// running, launching, pending, restarting, terminating, completed, skipped,
	// error, stopped or scheduled. It is not the same vocabulary as Result's
	// Summary, and deliberately so — Summary answers "what is true of this
	// service", which has words for a service nobody manages, and this answers
	// "where is the process", which has words for one that is between lives.
	State string `json:"state"`
	// Ready is the readiness verdict, which State cannot carry: a process can
	// be running and not serving.
	Ready bool `json:"ready"`
	// PID is the process's id, or zero when it has none.
	PID int `json:"pid"`
	// Restarts counts the attempts since this service last stayed up.
	Restarts int `json:"restarts"`
	// Detail explains the state: what it is waiting for, why it is restarting.
	Detail string `json:"detail,omitempty"`
	// Paused says the process is stopped by request. It is separate from State
	// because a paused process is Running and stays Running: it exists, it holds
	// what it holds, it is simply not being scheduled.
	Paused bool `json:"paused,omitempty"`
	// Groups are the runtime group labels the catalog gave it.
	Groups []string `json:"groups,omitempty"`
}

// Supervisor is a running `compose up` that a one-shot command can consult.
//
// # Why the domain layer defines this and not the API package
//
// The same reason StateStore and Lease live here: the thing being depended on
// is the capability, not the transport. `compose ls` wants to ask "what does the
// supervisor see"; that it asks over a unix socket is the command layer's
// business, and the implementation is injected there.
//
// Every method has to be able to answer "I do not know" rather than failing the
// command that asked: a one-shot command must work whether or not a supervisor
// happens to be running, which is why they return errors the caller is expected
// to fall back from.
type Supervisor interface {
	// Processes reports what the supervisor sees right now.
	Processes() ([]SupervisedProcess, error)
	// Stop takes one service down, through the supervisor that is watching it.
	// It fails when the supervisor is not watching that service, and the caller
	// then does it the way it does when there is no supervisor at all.
	Stop(name string) error
	// Restart brings one service back.
	Restart(name string) error
}

// supervisedByName is the supervisor's answer for one service, when there is a
// supervisor and it knows the service.
func (r *Runtime) supervisedByName(name string) (SupervisedProcess, bool) {
	if r.supervisor == nil {
		return SupervisedProcess{}, false
	}
	procs, err := r.supervisor.Processes()
	if err != nil {
		return SupervisedProcess{}, false
	}
	for _, p := range procs {
		if p.Name == name {
			return p, true
		}
	}
	return SupervisedProcess{}, false
}

// supervisedPID is the pid a supervisor reports for a service, or zero.
func (r *Runtime) supervisedPID(name string) int {
	if p, ok := r.supervisedByName(name); ok {
		return p.PID
	}
	return 0
}
