// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"context"
	"errors"
	"io"
	"testing"
)

// fakeSupervisor stands in for a running `compose up`. The domain layer talks to it
// through an interface precisely so that this test does not need one.
type fakeSupervisor struct {
	procs   []SupervisedProcess
	stopped []string
	err     error
}

func (f *fakeSupervisor) Processes() ([]SupervisedProcess, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.procs, nil
}

func (f *fakeSupervisor) Stop(name string) error {
	if f.err != nil {
		return f.err
	}
	for _, p := range f.procs {
		if p.Name == name {
			f.stopped = append(f.stopped, name)
			return nil
		}
	}
	return errors.New("not supervised")
}

func (f *fakeSupervisor) Restart(string) error { return f.err }

func supervisedRuntime(t *testing.T, cfg *Config, sup Supervisor) *Runtime {
	t.Helper()
	return NewRuntime(Options{
		Config: cfg, Supervisor: sup, Out: io.Discard, ErrOut: io.Discard, Namespace: "test",
	})
}

// TestListReportsWhatARunningSupervisorSees is the whole point of asking one:
// the rows say what the last command did, and a supervisor says what is true
// now — including that a service is between incarnations, which no row can
// express.
func TestListReportsWhatARunningSupervisorSees(t *testing.T) {
	cfg, _ := loadTest(t, "version: 2\nprocesses:\n  widget:\n    port: none\n", "")
	sup := &fakeSupervisor{procs: []SupervisedProcess{{
		Name: "widget", State: "Restarting", PID: 4242, Restarts: 3,
		Detail: "exit 2 after 1s; retrying in 4s",
	}}}

	res := supervisedRuntime(t, cfg, sup).List([]string{"widget"})
	if len(res) != 1 {
		t.Fatalf("got %d results, want 1", len(res))
	}
	got := res[0]
	if !got.Supervised {
		t.Error("the result does not say where the answer came from")
	}
	if got.Summary != "restarting" {
		t.Errorf("summary = %q, want restarting", got.Summary)
	}
	if got.PID != 4242 {
		t.Errorf("pid = %d, want the supervisor's 4242", got.PID)
	}
	if got.Restarts != 3 {
		t.Errorf("restarts = %d, want 3", got.Restarts)
	}
	for _, want := range []string{"retrying in 4s", "3 restarts"} {
		if !contains(got.Detail, want) {
			t.Errorf("detail = %q, want it to mention %q", got.Detail, want)
		}
	}
}

// TestListIsUnchangedWhenThereIsNoSupervisor is the property that keeps this
// from being a change to every machine that never runs one.
func TestListIsUnchangedWhenThereIsNoSupervisor(t *testing.T) {
	cfg, _ := loadTest(t, "version: 2\nprocesses:\n  widget:\n    port: none\n", "")

	plain := supervisedRuntime(t, cfg, nil).List([]string{"widget"})
	blind := supervisedRuntime(t, cfg, &fakeSupervisor{err: errors.New("no socket")}).List([]string{"widget"})

	for _, res := range []Result{plain[0], blind[0]} {
		if res.Supervised {
			t.Error("a result claims a supervisor answered when none did")
		}
		if res.Summary == "restarting" {
			t.Errorf("summary = %q, which only a supervisor can say", res.Summary)
		}
	}
}

// TestStopGoesThroughASupervisorThatIsWatching is the correctness half: a
// supervisor is the only party that can stop a process which is between
// incarnations, and asking it is also what keeps a restart already in flight
// from undoing the stop.
func TestStopGoesThroughASupervisorThatIsWatching(t *testing.T) {
	cfg, _ := loadTest(t, "version: 2\nprocesses:\n  widget:\n    port: none\n", "")
	sup := &fakeSupervisor{procs: []SupervisedProcess{{Name: "widget", State: "Running", PID: 99}}}
	rt := supervisedRuntime(t, cfg, sup)

	res := rt.Stop(context.Background(), []string{"widget"})
	if len(res) != 1 {
		t.Fatalf("got %d results, want 1", len(res))
	}
	if len(sup.stopped) != 1 || sup.stopped[0] != "widget" {
		t.Fatalf("the supervisor was asked to stop %v, want [widget]", sup.stopped)
	}
	if res[0].Failed {
		t.Errorf("a stop that went through the supervisor is reported as failed: %+v", res[0])
	}
	if res[0].Summary != StateStopped {
		t.Errorf("summary = %q, want %q", res[0].Summary, StateStopped)
	}
}

// TestStopFallsBackWhenTheSupervisorDoesNotKnowTheService: a supervisor that is
// running but not watching this service is not an error, and the code that has
// always stopped things is what should run.
func TestStopFallsBackWhenTheSupervisorDoesNotKnowTheService(t *testing.T) {
	cfg, _ := loadTest(t, "version: 2\nprocesses:\n  widget:\n    port: none\n", "")
	sup := &fakeSupervisor{procs: []SupervisedProcess{{Name: "other", State: "Running"}}}
	rt := supervisedRuntime(t, cfg, sup)

	res := rt.Stop(context.Background(), []string{"widget"})
	if len(sup.stopped) != 0 {
		t.Errorf("the supervisor was asked to stop %v, which it does not watch", sup.stopped)
	}
	// Nothing is running, so the fallback says exactly that rather than failing.
	if res[0].Failed {
		t.Errorf("stopping something that is not there is a failure: %+v", res[0])
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
