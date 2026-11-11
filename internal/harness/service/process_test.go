// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package service

import (
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// launchSleeper starts a long-lived throwaway process in its own session, the
// way a service is started, and returns its handle.
func launchSleeper(t *testing.T) Handle {
	t.Helper()
	bin, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep(1) on this machine")
	}
	h, err := Launch(LaunchSpec{
		BinPath: bin,
		LogPath: t.TempDir() + "/sleep.log",
		Dir:     t.TempDir(),
		Args:    []string{"300"},
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	t.Cleanup(func() { _ = SignalGroup(h.Pgid, syscall.SIGKILL) })
	return h
}

func TestLaunchPutsTheProcessInItsOwnSession(t *testing.T) {
	h := launchSleeper(t)

	// Setsid makes the child a session leader and a process-group leader, so
	// the pid it was launched with is the group that kill(-pgid) reaches.
	pgid, err := syscall.Getpgid(h.Pid)
	if err != nil {
		t.Fatalf("Getpgid: %v", err)
	}
	if pgid != h.Pid {
		t.Errorf("pgid = %d, want the pid %d (the child is not its own group leader)", pgid, h.Pid)
	}
	if h.Pgid != h.Pid {
		t.Errorf("handle pgid = %d, want %d", h.Pgid, h.Pid)
	}
	if h.StartTimeMS == 0 {
		t.Error("start time was not recorded; without it a recycled pid cannot be told from this process")
	}
}

func TestVerifyAcceptsTheLiveProcess(t *testing.T) {
	if !Verify(launchSleeper(t)) {
		t.Fatal("Verify rejected the process that was just launched")
	}
}

func TestVerifyRejectsAReusedPid(t *testing.T) {
	h := launchSleeper(t)
	h.StartTimeMS++ // a pid that came back would have a different start time
	if Verify(h) {
		t.Error("Verify accepted a process whose start time does not match — a reused pid would be mistaken for ours")
	}
}

func TestVerifyRejectsADifferentBinary(t *testing.T) {
	h := launchSleeper(t)
	other, err := exec.LookPath("true")
	if err != nil {
		t.Skip("no true(1) on this machine")
	}
	h.BinPath = other
	if Verify(h) {
		t.Error("Verify accepted a process running a different executable")
	}
}

func TestVerifyRejectsAZeroPid(t *testing.T) {
	if Verify(Handle{Pid: 0, Pgid: 0, StartTimeMS: 1, BinPath: "/bin/sh"}) {
		t.Error("Verify accepted a zero pid")
	}
}

func TestSignalGroupEndsTheProcessAndVerifyNotices(t *testing.T) {
	h := launchSleeper(t)

	if err := SignalGroup(h.Pgid, syscall.SIGKILL); err != nil {
		t.Fatalf("SignalGroup: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !Verify(h) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the process was still alive after SIGKILL to its group")
}

func TestSignalGroupOnAGoneGroupIsNotAnError(t *testing.T) {
	// A pgid nobody holds: ESRCH means the outcome asked for is already true.
	if err := SignalGroup(1<<30, syscall.SIGTERM); err != nil {
		t.Errorf("SignalGroup on a dead group returned %v, want nil", err)
	}
	if GroupAlive(1 << 30) {
		t.Error("GroupAlive reported a group that cannot exist as alive")
	}
}

func TestProcessStartMSIsStableForALiveProcess(t *testing.T) {
	h := launchSleeper(t)
	first := ProcessStartMS(h.Pid)
	if first == 0 {
		t.Fatal("ProcessStartMS returned 0 for a live process")
	}
	if second := ProcessStartMS(h.Pid); second != first {
		t.Errorf("start time changed between reads: %d then %d", first, second)
	}
	if first != h.StartTimeMS {
		t.Errorf("ProcessStartMS = %d, handle recorded %d", first, h.StartTimeMS)
	}
}

func TestListenersOnFindsTheProcessThatHoldsThePort(t *testing.T) {
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("no lsof on this machine")
	}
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

	if !PortInUse(port) {
		t.Errorf("PortInUse(%d) = false while this process is listening on it", port)
	}

	// Attribution goes through lsof, which can lag a freshly bound socket.
	want := os.Getpid()
	deadline := time.Now().Add(3 * time.Second)
	for {
		pids, err := ListenersOn(port)
		if err != nil {
			t.Fatalf("ListenersOn: %v", err)
		}
		for _, pid := range pids {
			if pid == want {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("ListenersOn(%d) = %v, never this test's pid %d", port, pids, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestPortInUseIsFalseForAFreePort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot bind a loopback listener: %v", err)
	}
	_, portStr, _ := net.SplitHostPort(l.Addr().String())
	port, _ := strconv.Atoi(portStr)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if PortInUse(port) {
		t.Errorf("PortInUse(%d) = true for a port nothing is bound to", port)
	}
}

// TestListeningPortsFindsWhatThisProcessListensOn: the answer comes from the
// machine, so the honest test is a listener this process really opened — the
// port it reports is one the test itself chose.
func TestListeningPortsFindsWhatThisProcessListensOn(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot bind a loopback listener: %v", err)
	}
	defer l.Close()

	_, portStr, _ := net.SplitHostPort(l.Addr().String())
	port, _ := strconv.Atoi(portStr)

	ports, err := ListeningPorts(os.Getpid())
	if err != nil {
		if strings.Contains(err.Error(), "lsof") {
			t.Skipf("no lsof on this machine: %v", err)
		}
		t.Fatalf("ListeningPorts: %v", err)
	}
	if !slices.Contains(ports, port) {
		t.Errorf("ListeningPorts(this process) = %v, want it to include %d", ports, port)
	}

	// A pid that is not listening anywhere is an empty list and not an error.
	// Zero stands for "there is no process here", which is the case the callers
	// hit when a service is between incarnations.
	if ports, err := ListeningPorts(0); err != nil || ports != nil {
		t.Errorf("ListeningPorts(0) = %v, %v, want nothing and no error", ports, err)
	}
}
