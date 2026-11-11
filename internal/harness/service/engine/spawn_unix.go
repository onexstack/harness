// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
)

// Spawn starts a process in its own session and returns a handle that can wait
// for it.
//
// # Why this is not service.Launch
//
// Launch detaches the process and releases it, which is exactly right for a
// one-shot command: `compose start` has to return. It is exactly wrong for a
// supervisor, because a process nobody waits for is a process whose exit nobody
// can see — and the exit is the event every restart decision is made from.
//
// The session handling is the same and deliberately so: Setsid keeps the
// supervisor's own Ctrl-C from reaching the services (the supervisor cascades
// the stop itself), makes pid, process group and session one number so a single
// kill reaches everything a service forked, and leaves the services running if
// the supervisor is killed outright — which is what "no daemon" has always
// meant here.
func Spawn(spec LaunchSpec) (Running, error) {
	flags := os.O_CREATE | os.O_WRONLY
	if spec.Truncate {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_APPEND
	}
	log, err := os.OpenFile(spec.LogPath, flags, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log %s: %w", spec.LogPath, err)
	}
	defer log.Close()

	if spec.Banner != "" {
		fmt.Fprintf(log, "%s\n", spec.Banner)
	}

	cmd := exec.Command(spec.BinPath, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	// Handed the file rather than an io.Writer, so the child writes to it
	// directly and exec starts no copying goroutine: Wait then means "the
	// process is gone", not "the process is gone and its output has drained".
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &spawned{cmd: cmd, pid: cmd.Process.Pid}, nil
}

type spawned struct {
	cmd  *exec.Cmd
	pid  int
	once sync.Once
	exit Exit
}

func (s *spawned) Pid() int { return s.pid }

func (s *spawned) Signal(sig syscall.Signal) error {
	return service.SignalGroup(s.pid, sig)
}

func (s *spawned) Alive() bool { return service.GroupAlive(s.pid) }

func (s *spawned) Wait() Exit {
	// Once, because there is one wait status per process and reading it twice
	// would mean the second reader blocking forever on a process that has
	// already been reaped.
	s.once.Do(func() { s.exit = waitFor(s.cmd) })
	return s.exit
}

// waitFor turns a finished command into an Exit.
func waitFor(cmd *exec.Cmd) Exit {
	err := cmd.Wait()
	at := time.Now()
	if err == nil {
		return Exit{Code: 0, At: at}
	}

	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		// The process never ran, or could not be reaped. Either way there is no
		// exit status to report, and 0 would be a lie.
		return Exit{Code: -1, Err: err, At: at}
	}
	// A process killed by a signal has no exit status: Go reports -1, and the
	// signal is the only thing that says what happened.
	if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return Exit{Code: -1, Signal: ws.Signal(), At: at}
	}
	return Exit{Code: ee.ExitCode(), At: at}
}

// Adopt takes over a process this supervisor did not start.
func Adopt(h service.Handle) Running { return &adopted{h: h} }

type adopted struct {
	h    service.Handle
	once sync.Once
	exit Exit
}

func (a *adopted) Pid() int { return a.h.Pid }

func (a *adopted) Signal(sig syscall.Signal) error {
	return service.SignalGroup(a.h.Pgid, sig)
}

func (a *adopted) Alive() bool { return service.Verify(a.h) }

func (a *adopted) Wait() Exit {
	a.once.Do(func() {
		for service.Verify(a.h) {
			time.Sleep(adoptTick)
		}
		a.exit = Exit{
			Code: -1,
			At:   time.Now(),
			Err:  fmt.Errorf("adopted process %d is gone", a.h.Pid),
		}
	})
	return a.exit
}
