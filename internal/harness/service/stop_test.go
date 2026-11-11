// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package service

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// testConfig builds a one-service catalog whose port is read out of a config
// file this test writes — the same path a real service's port takes, so the
// test exercises PortOf rather than a shortcut.
func testConfig(t *testing.T, name string, port int) *Config {
	t.Helper()
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, "configs")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "listen: 127.0.0.1:" + strconv.Itoa(port) + "\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "fake.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Config{
		BinDir:    filepath.Join(dir, "bin"),
		ConfigDir: cfgDir,
		LogDir:    filepath.Join(dir, "logs"),
		Timeouts:  Timeouts{Term: 1, Kill: 1},
		Processes: map[string]*Process{name: {Bin: "fake", Port: "listen"}},
		order:     []string{name},
		stderr:    io.Discard,
	}
}

// freePort hands out a port nothing is listening on. The window between the
// close and the caller's bind is a race no test can fully close; a busy port
// makes the test fail loudly rather than silently pass.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot bind a loopback listener: %v", err)
	}
	defer l.Close()
	_, portStr, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// waitForListener polls until lsof attributes the port to a pid. lsof lags a
// freshly bound socket, and every attribution path here goes through it, so a
// test that did not wait would be racing the tool rather than the code.
func waitForListener(t *testing.T, port int) []int {
	t.Helper()
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("no lsof on this machine")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		pids, err := ListenersOn(port)
		if err != nil {
			t.Fatalf("ListenersOn(%d): %v", port, err)
		}
		if len(pids) > 0 {
			return pids
		}
		if time.Now().After(deadline) {
			t.Fatalf("nothing was ever attributed to port %d", port)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// The port a test wants held is held by a second copy of this test binary,
// re-executed as a listener. A real listener rather than nc, for two reasons:
// PortInUse dials the port and nc's accept-one-then-exit shape made that dial
// flaky, and the executable is this test binary, which is emphatically not the
// service's binary — the situation --force exists for.
const (
	listenerHelperEnv  = "HARNESS_TEST_LISTEN_PORT"
	listenerHelperTest = "TestPortHolderHelper"
)

// TestPortHolderHelper is not a test: it is the process launchForeignListener
// starts. Run without the env var — which is how the ordinary test run reaches
// it — it does nothing.
func TestPortHolderHelper(t *testing.T) {
	port := os.Getenv(listenerHelperEnv)
	if port == "" {
		t.Skip("not the helper: this test only runs as a re-executed listener")
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatalf("%s=%q: %v", listenerHelperEnv, port, err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(n))
	if err != nil {
		t.Fatalf("listen on %d: %v", n, err)
	}
	defer l.Close()
	// Accept and drop: the point is to stay listening, not to serve anything.
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	select {}
}

// launchForeignListener starts the holder and leaves it running until the test
// ends.
//
// It is a child of this test process, launched with the same Release-not-Wait
// semantics a service is, so the forced stop leaves it a zombie until this
// binary exits — and killOne, which polls for the pid, spends its whole grace
// on it. That is why the forced test takes ~3s: the cost of holding a port with
// a real process rather than a fake one.
func launchForeignListener(t *testing.T, port int) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Skipf("cannot find this test binary: %v", err)
	}
	h, err := Launch(LaunchSpec{
		BinPath: exe,
		Args:    []string{"-test.run=^" + listenerHelperTest + "$"},
		Env:     map[string]string{listenerHelperEnv: strconv.Itoa(port)},
		LogPath: filepath.Join(t.TempDir(), "holder.log"),
		Dir:     t.TempDir(),
	})
	if err != nil {
		t.Fatalf("Launch(holder): %v", err)
	}
	t.Cleanup(func() { _ = SignalGroup(h.Pgid, syscall.SIGKILL) })
}

func TestForceIsWhatTakesAPortBack(t *testing.T) {
	const name = "fake"
	port := freePort(t)
	cfg := testConfig(t, name, port)
	launchForeignListener(t, port)
	waitForListener(t, port)

	ctx := context.Background()
	gentle := NewRuntime(Options{Config: cfg, Store: &memStore{}, Out: io.Discard, ErrOut: io.Discard})
	rec := gentle.Stop(ctx, []string{name})
	if len(rec) != 1 {
		t.Fatalf("Stop returned %d results, want 1", len(rec))
	}
	if !rec[0].Failed {
		t.Fatalf("stop killed a process it could not account for; got %+v", rec[0])
	}
	if !strings.Contains(rec[0].Detail, "still held") {
		t.Errorf("the refusal does not say the port is still held: %q", rec[0].Detail)
	}
	if !PortInUse(port) {
		t.Fatal("the holder is gone, so the second half of this test would prove nothing")
	}

	// Same port, same holder, one flag different.
	forced := NewRuntime(Options{Config: cfg, Store: &memStore{}, Force: true, Out: io.Discard, ErrOut: io.Discard})
	res := forced.Stop(ctx, []string{name})
	if res[0].Failed {
		t.Fatalf("--force did not take the port back: %+v", res[0])
	}
	if res[0].Summary != StateStopped {
		t.Errorf("summary = %q, want %q", res[0].Summary, StateStopped)
	}
	if PortInUse(port) {
		t.Errorf("port %d is still held after a forced stop", port)
	}
}

func TestForceDoesNotSignalThisProcess(t *testing.T) {
	// The listener is this test binary. If the self/ancestor guard were lost,
	// --force would SIGTERM and then SIGKILL the process running the tests —
	// a brutal failure, which is the correct one for a guard whose absence
	// would kill whichever shell happened to launch harness.
	const name = "fake"
	port := freePort(t)
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Skipf("cannot bind %d: %v", port, err)
	}
	defer l.Close()

	pids := waitForListener(t, port)
	found := false
	for _, pid := range pids {
		if pid == os.Getpid() {
			found = true
		}
	}
	if !found {
		t.Skipf("lsof attributed %d to %v, not this pid %d", port, pids, os.Getpid())
	}

	rt := NewRuntime(Options{
		Config: testConfig(t, name, port), Store: &memStore{},
		Force: true, Out: io.Discard, ErrOut: io.Discard,
	})
	if h := rt.stopPortHolders(name, port); len(h.killed) > 0 || len(h.left) > 0 {
		t.Errorf("stopPortHolders touched something, and the only thing on %d is this test: %+v", port, h)
	}
	if !PortInUse(port) {
		t.Error("this process's own listener was signalled")
	}
}

func TestForceOnAStoppedServiceIsANoOp(t *testing.T) {
	// Nothing is listening, so there is nothing to take back: --force must
	// succeed quietly rather than fail because it found no victim.
	const name = "fake"
	port := freePort(t)
	rt := NewRuntime(Options{
		Config: testConfig(t, name, port), Store: &memStore{},
		Force: true, Out: io.Discard, ErrOut: io.Discard,
	})

	res := rt.Stop(context.Background(), []string{name})
	if res[0].Failed {
		t.Errorf("stopping a service that is not running failed: %+v", res[0])
	}
	if res[0].Summary != StateStopped {
		t.Errorf("summary = %q, want %q", res[0].Summary, StateStopped)
	}
}

func TestForcedStopIsANoOpOnDryRun(t *testing.T) {
	// --dry-run must not be able to kill anything, --force or not: a preview
	// that stops what it was describing is worse than no preview at all.
	const name = "fake"
	port := freePort(t)
	launchForeignListener(t, port)
	waitForListener(t, port)

	rt := NewRuntime(Options{
		Config: testConfig(t, name, port), Store: &memStore{},
		Force: true, DryRun: true, Out: io.Discard, ErrOut: io.Discard,
	})
	res := rt.Stop(context.Background(), []string{name})
	if res[0].Summary != StatePlanned {
		t.Errorf("summary = %q, want %q", res[0].Summary, StatePlanned)
	}
	if !strings.Contains(res[0].Detail, "would kill every process holding") {
		t.Errorf("the preview does not say what --force would do: %q", res[0].Detail)
	}
	if !PortInUse(port) {
		t.Error("a dry run killed the process it was describing")
	}
}
