// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSpawnMirrorsWhatTheEngineAsksFor uses the same shape of specification the
// engine builds, down to the environment and the working directory, because the
// difference between a primitive that works and one that works where it is
// called is exactly the sort of thing that hides in the arguments.
func TestSpawnMirrorsWhatTheEngineAsksFor(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "out.log")
	env := append(os.Environ(), "ONEX_PROC_NAME=a", "ONEX_NAMESPACE=test")
	home, _ := os.UserHomeDir()

	run, err := Spawn(LaunchSpec{
		BinPath:  "/bin/sh",
		Args:     []string{"-c", "echo to-stdout; sleep 5"},
		Env:      env,
		Dir:      home,
		LogPath:  log,
		Truncate: true,
	})
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	if !run.Alive() {
		t.Fatal("not alive immediately after Spawn")
	}
	time.Sleep(300 * time.Millisecond)
	if !run.Alive() {
		t.Errorf("gone after 300ms; exit = %+v", run.Wait())
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "to-stdout") {
		t.Errorf("log = %q, want the process's output", b)
	}
	_ = run.Signal(sigKill())
	run.Wait()
}

func TestSpawnWritesToTheLogAndReportsTheExit(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "out.log")

	run, err := Spawn(LaunchSpec{
		BinPath:  "/bin/sh",
		Args:     []string{"-c", "echo hello; exit 3"},
		Dir:      dir,
		LogPath:  log,
		Truncate: true,
	})
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	exit := run.Wait()
	if exit.Code != 3 {
		t.Errorf("exit = %+v, want code 3", exit)
	}

	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the log was not written: %v", err)
	}
	if !strings.Contains(string(b), "hello") {
		t.Errorf("log = %q, want it to hold the process's output", b)
	}
}

func TestSpawnAppendsWhenAskedNotToTruncate(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "out.log")

	first, err := Spawn(LaunchSpec{
		BinPath: "/bin/sh", Args: []string{"-c", "echo first"},
		Dir: dir, LogPath: log, Truncate: true,
	})
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	first.Wait()

	second, err := Spawn(LaunchSpec{
		BinPath: "/bin/sh", Args: []string{"-c", "echo second"},
		Dir: dir, LogPath: log, Truncate: false,
		Banner: "=== restart #1 ===",
	})
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	second.Wait()

	b, _ := os.ReadFile(log)
	got := string(b)
	for _, want := range []string{"first", "=== restart #1 ===", "second"} {
		if !strings.Contains(got, want) {
			t.Errorf("log does not hold %q:\n%s", want, got)
		}
	}
}

func TestSpawnReportsASignalRatherThanAnExitCode(t *testing.T) {
	dir := t.TempDir()
	run, err := Spawn(LaunchSpec{
		BinPath: "/bin/sh", Args: []string{"-c", "sleep 30"},
		Dir: dir, LogPath: filepath.Join(dir, "out.log"), Truncate: true,
	})
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	if !run.Alive() {
		t.Fatal("the process is not running")
	}
	if err := run.Signal(sigKill()); err != nil {
		t.Fatalf("Signal: %v", err)
	}
	exit := run.Wait()
	if exit.Signal != sigKill() {
		t.Errorf("exit = %+v, want it to name the signal", exit)
	}
	// What a reader is shown. A prefix on top of the signal's own name would
	// read "killed by killed", which is the sort of thing that survives because
	// nobody reads the message they wrote.
	if got := exit.String(); got != sigKill().String() {
		t.Errorf("exit.String() = %q, want %q", got, sigKill().String())
	}
	if run.Alive() {
		t.Error("the process group is still there")
	}
}

func TestWaitIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	run, err := Spawn(LaunchSpec{
		BinPath: "/bin/sh", Args: []string{"-c", "exit 7"},
		Dir: dir, LogPath: filepath.Join(dir, "out.log"), Truncate: true,
	})
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	if got := run.Wait().Code; got != 7 {
		t.Errorf("first Wait = %d, want 7", got)
	}
	// A second reader must not block on a process that has already been reaped.
	done := make(chan int, 1)
	go func() { done <- run.Wait().Code }()
	select {
	case got := <-done:
		if got != 7 {
			t.Errorf("second Wait = %d, want 7", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the second Wait blocked")
	}
}
