// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v3/process"
)

// Launch starts a service in its own session and returns a handle to it.
//
// # Why Setsid and not Setpgid
//
// Setpgid (what pkg/agentcli uses) keeps the child inside this session.
// A service must leave it: with no controlling terminal it cannot be reached by
// the SIGHUP that follows the CLI's exit or the terminal closing, which is what
// the old script's `nohup`/`trap ” HUP` bought, and it cannot be killed by a
// signal aimed at the shell's process group.
//
// Setsid makes the child a session leader *and* a process-group leader, so
// pid == pgid == sid, and kill(-pgid, sig) reaches everything the service
// forked — the guarantee the old script built out of a parent-walk over `ps`.
//
// agentcli's helpers are deliberately not reused: they set Setpgid, and they
// set WaitDelay/Cancel because their caller Waits on the child. This one is
// Released instead, so there is nothing to wait for and no zombie to reap.
func Launch(spec LaunchSpec) (Handle, error) {
	logf, err := os.OpenFile(spec.LogPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return Handle{}, fmt.Errorf("open log %s: %w", spec.LogPath, err)
	}
	defer logf.Close()

	// The config flag is omitted rather than passed empty when there is no
	// config to point at. Every real service has one, so this exists for the
	// primitive's own tests — which start arbitrary programs — and it keeps the
	// rule "do not hand a program an argument it was not given".
	args := spec.Args
	if spec.ConfigPath != "" {
		args = append([]string{"--config", spec.ConfigPath}, spec.Args...)
	}
	cmd := exec.Command(spec.BinPath, args...)
	cmd.Dir = spec.Dir
	cmd.Env = os.Environ()
	for k, v := range spec.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stdout = logf
	cmd.Stderr = logf
	cmd.Stdin = nil
	// No Setpgid beside Setsid: setsid() runs first and the following setpgid()
	// fails with EPERM on a fresh session leader.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return Handle{}, err
	}

	h := Handle{Pid: cmd.Process.Pid, Pgid: cmd.Process.Pid, BinPath: spec.BinPath}
	h.StartTimeMS = pollCreateTime(h.Pid, time.Second)

	// Release, do not Wait: the CLI exits immediately and the child is adopted
	// by init, which reaps it. Waiting here would block until the service
	// stopped, which is the whole lifetime of the thing.
	_ = cmd.Process.Release()
	return h, nil
}

// pollCreateTime reads a process's start time, retrying briefly: the process is
// visible to the kernel the instant Start returns, but gopsutil's lookup can
// still miss it for a few milliseconds.
func pollCreateTime(pid int, within time.Duration) int64 {
	deadline := time.Now().Add(within)
	for {
		if p, err := process.NewProcess(int32(pid)); err == nil {
			if ct, err := p.CreateTime(); err == nil && ct > 0 {
				return ct
			}
		}
		if time.Now().After(deadline) {
			return 0
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Verify reports whether the handle is still the same live process.
//
// Every term kills one failure mode, and dropping any of them turns "we know
// this is our process" into "a process with this pid exists":
//
//   - NewProcess: the pid exists at all.
//   - CreateTime equal to the recorded value: the pid has not been recycled.
//   - Exe same file as the recorded binary: it is our binary, not a stranger's.
//   - Getpgid equal to the recorded group: it is still the group leader we
//     created, not a same-binary process that happens to hold the pid.
func Verify(h Handle) bool {
	if h.Pid <= 0 {
		return false
	}
	p, err := process.NewProcess(int32(h.Pid))
	if err != nil {
		return false
	}
	if ct, err := p.CreateTime(); err != nil || ct != h.StartTimeMS {
		return false
	}
	if h.BinPath != "" {
		exe, err := p.Exe()
		if err != nil || !sameFile(exe, h.BinPath) {
			return false
		}
	}
	pgid, err := syscall.Getpgid(h.Pid)
	if err != nil || pgid != h.Pgid {
		return false
	}
	return true
}

// SignalGroup sends sig to the process group led by pgid. ESRCH means it is
// already gone, which is the outcome being asked for.
func SignalGroup(pgid int, sig syscall.Signal) error {
	if pgid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pgid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

// GroupAlive reports whether any process is still in the group.
func GroupAlive(pgid int) bool {
	return pgid > 0 && syscall.Kill(-pgid, 0) == nil
}

// ProcessStartMS returns a process's start time in milliseconds since the
// epoch, or 0 when it cannot be read.
func ProcessStartMS(pid int) int64 {
	if pid <= 0 {
		return 0
	}
	p, err := process.NewProcess(int32(pid))
	if err != nil {
		return 0
	}
	ct, err := p.CreateTime()
	if err != nil {
		return 0
	}
	return ct
}

// ExeOf returns the path of the file a process is running.
func ExeOf(pid int) (string, error) {
	p, err := process.NewProcess(int32(pid))
	if err != nil {
		return "", err
	}
	return p.Exe()
}

// PortInUse reports whether anything is listening on the loopback port.
//
// A dial, not a /proc or netstat lookup: every service here binds 0.0.0.0 or
// 127.0.0.1, so a successful loopback connect is exactly "someone is listening".
// gopsutil's net.Connections is NOT used — on darwin it shells out to
// `netstat -i tcp` and does not return a dependable LISTEN-to-pid map.
func PortInUse(port int) bool {
	if port <= 0 {
		return false
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// ListenersOn returns the pids listening on port.
//
// This is the one place a subprocess earns its keep: lsof ships with macOS, the
// old script already depends on it, and nothing in-process gives a reliable
// LISTEN-to-pid map there. When lsof is unavailable the error says so, and the
// caller treats the listener as unattributable rather than guessing.
func ListenersOn(port int) ([]int, error) {
	if port <= 0 {
		return nil, nil
	}
	out, err := exec.Command("lsof", "-nP", "-ti", fmt.Sprintf("tcp:%d", port), "-sTCP:LISTEN").Output()
	if err != nil {
		var exitErr *exec.ExitError
		// lsof exits 1 with no output when nothing matches, which is not a failure.
		if errors.As(err, &exitErr) && len(out) == 0 {
			return nil, nil
		}
		return nil, fmt.Errorf("lsof tcp:%d: %w", port, err)
	}
	var pids []int
	for _, line := range strings.Fields(string(out)) {
		if p, err := strconv.Atoi(line); err == nil {
			pids = append(pids, p)
		}
	}
	return pids, nil
}

// ListeningPorts returns the TCP ports a process is listening on.
//
// The other direction of ListenersOn, and the same tool for the same reason:
// what a process has bound is a fact about the machine, and the process's own
// config only says where it was asked to listen. The two can disagree — a
// service that read a different file, a port it picked itself, a second listener
// nobody configured — and this is the answer that has no opinion in it.
//
// A process that is not listening anywhere is an empty list and not an error:
// most processes, most of the time.
func ListeningPorts(pid int) ([]int, error) {
	if pid <= 0 {
		return nil, nil
	}
	out, err := exec.Command("lsof", "-nP", "-a", "-p", strconv.Itoa(pid), "-iTCP", "-sTCP:LISTEN").Output()
	if err != nil {
		var exitErr *exec.ExitError
		// lsof exits 1 with no output when nothing matches, which is not a failure.
		if errors.As(err, &exitErr) && len(out) == 0 {
			return nil, nil
		}
		return nil, fmt.Errorf("lsof -p %d: %w", pid, err)
	}

	// One line per socket, its columns separated by whitespace:
	//
	//   ox-agent 1234 colin 23u IPv6 0x… 0t0 TCP *:8188 (LISTEN)
	//
	// The address is the column before the state, and ParseAddrPort takes the
	// port out of it whether it is `*:8188`, `127.0.0.1:8188` or `[::1]:8188`.
	seen := map[int]bool{}
	var ports []int
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.Contains(fields[len(fields)-1], "LISTEN") {
			continue
		}
		port, perr := ParseAddrPort(fields[len(fields)-2])
		if perr != nil || port <= 0 || seen[port] {
			continue
		}
		seen[port] = true
		ports = append(ports, port)
	}
	sort.Ints(ports)
	return ports, nil
}

// Ancestors returns the pids above pid, nearest first. Used only to avoid
// signalling our own callers.
func Ancestors(pid int) []int {
	var out []int
	cur := pid
	for i := 0; i < 8; i++ {
		p, err := process.NewProcess(int32(cur))
		if err != nil {
			break
		}
		pp, err := p.Ppid()
		if err != nil || pp <= 1 {
			break
		}
		out = append(out, int(pp))
		cur = int(pp)
	}
	return out
}

// sigTerm and sigKill name the two signals the stop path sends, so that the
// code deciding when to send them does not have to name a platform constant to
// say so.
// signalPID sends sig to one process (not its group); sig 0 only probes. The
// error is returned as syscall gives it, because callers read ESRCH as "already
// gone" and a probe's nil as "still alive". It exists so callers that do not
// care about the process model do not reach for syscall themselves —
// syscall.Kill does not exist on Windows.
func signalPID(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return syscall.ESRCH
	}
	return syscall.Kill(pid, sig)
}

func sigTerm() syscall.Signal { return syscall.SIGTERM }

func sigKill() syscall.Signal { return syscall.SIGKILL }

// probeExec runs one exec check: exit status 0 is a pass.
//
// It deliberately does not go through Launch. Launch detaches the process into
// its own session and releases it without waiting, which is right for a service
// and wrong for a check: a probe nobody waits for is one whose output cannot be
// reported, and a probe that outlives its timeout cannot be stopped.
//
// The check gets its own process group so that a timeout reaches whatever the
// shell started rather than only the shell — `curl … | grep …` is one command
// as far as a caller is concerned, and killing half of it leaves the other half
// holding the terminal.
func probeExec(ctx context.Context, e *ExecProbe, t ProbeTarget) error {
	shell := t.ShellArgs
	if len(shell) == 0 {
		shell = []string{defaultShellCommand, defaultShellArgument}
	}
	cmd := exec.CommandContext(ctx, shell[0], append(shell[1:], e.Command)...)
	cmd.Dir = e.WorkingDir
	if cmd.Dir == "" {
		cmd.Dir = t.Dir
	}
	cmd.Env = t.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%q did not succeed: %v%s", e.Command, err, detail(out))
	}
	return nil
}

// detail renders a failing check's output as a suffix, or nothing when it said
// nothing: an error message that ends in a bare colon is worse than one that
// ends in the reason.
func detail(out []byte) string {
	s := strings.TrimSpace(string(out))
	if s == "" {
		return ""
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i] + " …"
	}
	return ": " + s
}
