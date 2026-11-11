// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package service

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// mkbin writes a stand-in for a built service binary. Two checkouts that both
// run a service called "agent" produce two of these, with the same name and
// different paths — which is the whole problem.
func mkbin(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRowIsOursIsNotSatisfiedByAnotherCheckoutsBinary is the second invariant,
// now that the store's key carries the namespace.
//
// The first is the key: the handle a Runtime holds is scoped to one namespace
// (see store.ForCheckout and TestTwoNamespacesDoNotShareARow in the store
// package), so only a row this namespace wrote can reach this code at all. What
// is left is a row that says it is ours and whose bin_path says otherwise —
// a hand-edited database, or a bin_dir that moved out from under an old row.
// Verify would accept it, because Verify asks whether the process is the one the
// row recorded, not whether the row is this binary's.
func TestRowIsOursIsNotSatisfiedByAnotherCheckoutsBinary(t *testing.T) {
	cfg := testConfig(t, "agent", 18181)
	r := NewRuntime(Options{Config: cfg, Out: io.Discard, ErrOut: io.Discard})

	ours := mkbin(t, cfg.BinPath("agent"))
	theirs := mkbin(t, filepath.Join(t.TempDir(), "fake"))

	for _, tc := range []struct {
		name string
		row  *store.LocalService
		want bool
	}{
		{"our own row", &store.LocalService{Name: "agent", Pid: 4242, BinPath: ours}, true},
		{"another checkout's row", &store.LocalService{Name: "agent", Pid: 4242, BinPath: theirs}, false},
		{"a row with no bin_path", &store.LocalService{Name: "agent", Pid: 4242}, false},
		{"no row at all", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := r.rowIsOurs("agent", tc.row); got != tc.want {
				t.Errorf("rowIsOurs = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestListDoesNotReportAnotherCheckoutsProcess is what the guard is for at the
// table level: a row naming another checkout's binary, alive or not, must not
// become this service's pid, state or "crashed".
func TestListDoesNotReportAnotherCheckoutsProcess(t *testing.T) {
	cfg := testConfig(t, "agent", 18181)
	mkbin(t, cfg.BinPath("agent"))
	theirs := mkbin(t, filepath.Join(t.TempDir(), "fake"))

	st := &memStore{rows: map[string]*store.LocalService{
		"agent": {Name: "agent", BinPath: theirs, Pid: os.Getpid(), ProcStartMS: 1},
	}}
	r := NewRuntime(Options{Config: cfg, Store: st, Out: io.Discard, ErrOut: io.Discard})

	got := r.List([]string{"agent"})
	if len(got) != 1 {
		t.Fatalf("List returned %d results, want 1", len(got))
	}
	res := got[0]

	// The pid here is this very test process, whose start time does not match
	// the row's, so Verify would already refuse. The path check has to refuse
	// for a row that Verify would have accepted, which is why it is asserted
	// on the predicate and not only here.
	if res.PID != 0 {
		t.Errorf("List reported pid %d from another checkout's row", res.PID)
	}
	switch res.Summary {
	case StateRunning, StateCrashed:
		t.Errorf("List reports %q for a service whose row belongs to another checkout", res.Summary)
	}
}
