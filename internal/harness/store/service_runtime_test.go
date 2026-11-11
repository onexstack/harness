// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"errors"
	"testing"
)

func TestServiceRuntimeRoundTrip(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/harness")

	if _, err := st.GetServiceRuntime("iam"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get on an empty table = %v, want ErrNotFound", err)
	}

	in := &ServiceRuntime{
		Name:              "iam",
		DesiredState:      DesiredRunning,
		State:             "Running",
		Ready:             true,
		RestartCount:      2,
		Generation:        7,
		ExitCode:          -1,
		ReadyAt:           1700000000,
		SupervisorPid:     991,
		SupervisorStartMS: 1700000000123,
		Groups:            []string{"core", "auth"},
	}
	if err := st.PutServiceRuntime(in); err != nil {
		t.Fatalf("Put: %v", err)
	}

	out, err := st.GetServiceRuntime("iam")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !out.Ready || out.State != "Running" || out.RestartCount != 2 || out.Generation != 7 {
		t.Errorf("observation round-trip lost: %+v", out)
	}
	if len(out.Groups) != 2 || out.Groups[0] != "core" || out.Groups[1] != "auth" {
		t.Errorf("groups round-trip lost: %v", out.Groups)
	}
	if out.SupervisorPid != 991 || out.SupervisorStartMS != 1700000000123 {
		t.Errorf("supervisor identity round-trip lost: pid=%d start=%d",
			out.SupervisorPid, out.SupervisorStartMS)
	}
	if out.UpdatedAt == 0 {
		t.Error("updated_at was not stamped")
	}
}

func TestServiceRuntimeGroupsAreEmptyWhenUnset(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/harness")

	if err := st.PutServiceRuntime(&ServiceRuntime{Name: "iam", ExitCode: -1}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	out, err := st.GetServiceRuntime("iam")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	// An empty column is no groups, not one empty group — otherwise `ls --groups
	// ""` would match every service that declared nothing.
	if len(out.Groups) != 0 {
		t.Errorf("Groups = %v, want none", out.Groups)
	}
}

func TestBumpStopEpochCountsStops(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/harness")

	// A stop of a service that was never supervised still has to be recorded:
	// the supervisor it is aimed at may not have started yet.
	first, err := st.BumpStopEpoch("iam")
	if err != nil {
		t.Fatalf("BumpStopEpoch: %v", err)
	}
	if first != 1 {
		t.Errorf("first epoch = %d, want 1", first)
	}

	rt, err := st.GetServiceRuntime("iam")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if rt.DesiredState != DesiredStopped {
		t.Errorf("DesiredState = %q, want %q", rt.DesiredState, DesiredStopped)
	}
	if rt.ExitCode != -1 {
		t.Errorf("ExitCode = %d, want -1 (no exit observed yet)", rt.ExitCode)
	}

	second, err := st.BumpStopEpoch("iam")
	if err != nil {
		t.Fatalf("BumpStopEpoch: %v", err)
	}
	// Incrementing rather than setting is what lets a restarter tell a stop it
	// has already honoured from one that arrived after its last read.
	if second != 2 {
		t.Errorf("second epoch = %d, want 2", second)
	}
}

func TestMarkDesiredDoesNotBumpTheStopEpoch(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/harness")

	if _, err := st.BumpStopEpoch("iam"); err != nil {
		t.Fatalf("BumpStopEpoch: %v", err)
	}
	if err := st.MarkDesired("iam", DesiredRunning); err != nil {
		t.Fatalf("MarkDesired: %v", err)
	}

	rt, err := st.GetServiceRuntime("iam")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if rt.DesiredState != DesiredRunning {
		t.Errorf("DesiredState = %q, want %q", rt.DesiredState, DesiredRunning)
	}
	// Starting again is not a stop. If it moved the epoch, a restarter waiting
	// out a backoff would read a different number than it recorded and stand
	// down for no reason.
	if rt.StopEpoch != 1 {
		t.Errorf("StopEpoch = %d, want 1 (unchanged by a start)", rt.StopEpoch)
	}
}

// TestAnObservedStateWriteCannotUndoAStop is the property the whole two-table
// split exists for, at its narrowest: a supervisor writes back a snapshot it
// read before a stop landed.
func TestAnObservedStateWriteCannotUndoAStop(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/harness")

	if err := st.PutServiceRuntime(&ServiceRuntime{
		Name: "agent", DesiredState: DesiredRunning, State: "Running", ExitCode: -1,
	}); err != nil {
		t.Fatalf("Put: %v", err)
	}

	// The supervisor's snapshot: read at epoch 0, desired running.
	stale, err := st.GetServiceRuntime("agent")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	// A stop arrives from another process while the supervisor is mid-backoff.
	if _, err := st.BumpStopEpoch("agent"); err != nil {
		t.Fatalf("BumpStopEpoch: %v", err)
	}

	// The supervisor now writes its snapshot back.
	stale.State = "Restarting"
	if err := st.PutServiceRuntime(stale); err != nil {
		t.Fatalf("Put: %v", err)
	}

	got, err := st.GetServiceRuntime("agent")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.StopEpoch != 1 {
		t.Errorf("StopEpoch = %d, want 1: the observed-state write reverted the stop", got.StopEpoch)
	}
	if got.DesiredState != DesiredStopped {
		t.Errorf("DesiredState = %q, want %q: the observed-state write reverted the stop",
			got.DesiredState, DesiredStopped)
	}
	// The observation itself must still land — the write is narrowed, not ignored.
	if got.State != "Restarting" {
		t.Errorf("State = %q, want %q", got.State, "Restarting")
	}
}

// TestTheTwoTablesDoNotClobberEachOther pins the reason the runtime state is a
// second table rather than more columns: the one-shot path writes its row whole.
func TestTheTwoTablesDoNotClobberEachOther(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/harness")

	if err := st.PutServiceRuntime(&ServiceRuntime{
		Name: "jobserver", DesiredState: DesiredRunning, State: "Running",
		Generation: 3, SupervisorPid: 991, ExitCode: -1,
	}); err != nil {
		t.Fatalf("Put runtime: %v", err)
	}

	// A `compose start` run by hand, racing the supervisor, writes all of its own
	// columns from a struct that knows nothing about the runtime state.
	if err := st.PutLocalService(&LocalService{
		Name: "jobserver", Bin: "oai-jobserver", Pid: 4242, Pgid: 4242, LastAction: "start",
	}); err != nil {
		t.Fatalf("Put local service: %v", err)
	}

	got, err := st.GetServiceRuntime("jobserver")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Generation != 3 || got.SupervisorPid != 991 || got.State != "Running" {
		t.Errorf("the one-shot write erased the supervisor's bookkeeping: %+v", got)
	}
}

func TestServiceRuntimesAreScopedToTheirNamespace(t *testing.T) {
	base := openTestStore(t)
	one := ns(t, base, "/repo/onex")
	two := ns(t, base, "/repo/harness")

	if err := one.PutServiceRuntime(&ServiceRuntime{Name: "agent", State: "Running", ExitCode: -1}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, err := two.GetServiceRuntime("agent"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-namespace read = %v, want ErrNotFound", err)
	}

	rows, err := two.ListServiceRuntimes()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("the other namespace sees %d rows, want 0", len(rows))
	}
}
