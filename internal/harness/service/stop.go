// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// forceGraceSeconds is the SIGTERM grace a --force stop gives, in place of the
// configured 20s (30s for jobserver). The flag says the caller has already
// given up on being asked nicely, so there is nothing to wait for — only long
// enough for a process that still can to release its port.
const forceGraceSeconds = 3

// Stop stops each service, in stop order (jobserver first, so its lease window
// opens as early as possible).
func (r *Runtime) Stop(ctx context.Context, names []string) []Result {
	order := r.cfg.StopNames(names)
	r.fit(order)
	out := make([]Result, 0, len(order))
	for _, name := range order {
		rep := r.stopOne(name)
		r.show(rep)
		out = append(out, rep.result)
	}
	return out
}

// Restart is stop-then-start per service, in the order that keeps jobserver's
// lease from sitting in front of a service that is ready to serve.

func (r *Runtime) stopOne(name string) report {
	started := time.Now()
	res := Result{Service: name, Action: ActionStop}
	if port, err := r.cfg.PortOf(name); err == nil {
		res.Port = port
	}
	res.Bin = r.cfg.Process(name).Bin

	row, _ := r.getRow(name)
	port := res.Port
	rep := report{result: res}

	if r.dryRun {
		res.Summary, rep.planned = StatePlanned, true
		switch {
		case r.force && port > 0 && PortInUse(port):
			rep.reason = fmt.Sprintf("would kill every process holding %d, whatever started it", port)
		case row != nil && row.Pid > 0 && r.rowIsOurs(name, row) && Verify(handleOf(row)):
			rep.reason = fmt.Sprintf("would stop pid %d and its process group", row.Pid)
		default:
			rep.reason = "nothing of this service is running"
		}
		res.Detail = rep.reason
		rep.result = res
		return rep
	}

	// A supervisor watching this service is asked first.
	//
	// It is the only party that can stop a process which is between
	// incarnations — the old one is already gone, so there is nothing here to
	// signal, and the only trace a stop can leave is the one the supervisor
	// reads when its backoff expires. Asking it is also what keeps a restart
	// that is already in flight from undoing this.
	//
	// A supervisor that is not there, or does not know this service, is not an
	// error: the code below is what has always stopped things, and it is what
	// runs when nothing is supervising.
	if r.supervisor != nil {
		// The pid is read before the stop, not after: afterwards there is no
		// process to read it from, and the line a reader gets would say nothing
		// about what was taken down.
		was := r.supervisedPID(name)
		if stopErr := r.supervisor.Stop(name); stopErr == nil {
			// oldPid and not reason: reason is what this package uses to say a
			// stop failed, and a stop that worked would then be reported as one
			// that did not.
			rep.oldPid = was
			res.Summary, res.Detail = StateStopped, ""
			rep.result = res
			r.clearStopped(name, row, false)
			r.record(name, ActionStop, "ok", was, "stopped through the supervisor watching it", started)
			return rep
		}
	}

	if row != nil && row.Pid > 0 && r.rowIsOurs(name, row) && Verify(handleOf(row)) {
		rep.oldPid = row.Pid
		if forced, _ := r.terminateReport(row); forced {
			rep.notes = append(rep.notes, r.sigkillNote(name))
		}
	}
	if port > 0 && PortInUse(port) {
		// Reconciliation: a service started by hand, or by another script, has
		// no row here. Only the pid is signalled — never its group, which may
		// well be the shell that launched it. Who may be signalled at all is
		// stopPortHolders' decision.
		held := r.stopPortHolders(name, port)
		if len(held.killed) > 0 {
			rep.stopped = held.killed
			if rep.oldPid == 0 && len(held.killed) == 1 {
				rep.oldPid = held.pids[0]
			}
		}
		if len(held.left) > 0 {
			res.Failed = true
			res.Summary = StateFailed
			res.Cause = CausePortHeld
			res.Detail = fmt.Sprintf("port %d is still held by %s", port, strings.Join(held.left, ", "))
			rep.result = res
			rep.reason = res.Detail
			r.record(name, ActionStop, "failed", 0, res.Detail, started)
			return rep
		}
	}

	res.Summary = StateStopped
	res.Process, res.PortS = ProcDead, PortFree
	if row != nil {
		res.PID = row.Pid
	}
	rep.result = res
	r.clearStopped(name, row, len(rep.stopped) > 0)
	r.record(name, ActionStop, "ok", 0, "", started)
	return rep
}

// stopPortHolders stops the processes holding port that this service's binary
// accounts for but which we did not launch. It reports whether a forced kill
// was needed.
//
// Only a process running this service's own binary is signalled: something
// else on the port is reported, never killed, because this command stops OneX
// services and not whatever else happens to be running. --force is what lifts
// that test — taking the port back from a process this command cannot account
// for is the whole point of the flag.
//
// One line is not crossed either way: harness itself and its ancestors are never
// signalled. A service that inherited this process's group would otherwise be
// able to kill the command midway through stopping it.
// holders is what one look at a port turned up: the processes this command
// stopped, and the ones it deliberately did not. Both are described the way a
// line of output will show them.
type holders struct {
	killed []string // "79460 (an ox-jobserver from another checkout)"
	left   []string // "34795 (nc)"
	pids   []int    // the killed pids, in the same order
}

func (r *Runtime) stopPortHolders(name string, port int) holders {
	var h holders
	pids, err := ListenersOn(port)
	if err != nil || len(pids) == 0 {
		return h
	}
	want := r.cfg.BinPath(name)
	for _, pid := range pids {
		if r.isSelfOrAncestor(pid) {
			continue
		}
		exe, err := ExeOf(pid)
		ours := err == nil && sameFile(exe, want)
		if !ours && !r.force {
			h.left = append(h.left, fmt.Sprintf("%d (%s)", pid, r.describe(exe, want)))
			continue
		}
		killOne(pid, syscall.SIGTERM, r.termGrace(name))
		h.killed = append(h.killed, fmt.Sprintf("%d (%s)", pid, r.describe(exe, want)))
		h.pids = append(h.pids, pid)
	}
	if pids, _ = ListenersOn(port); len(pids) > 0 {
		for _, pid := range pids {
			if r.isSelfOrAncestor(pid) {
				continue
			}
			if !r.force {
				if exe, err := ExeOf(pid); err != nil || !sameFile(exe, want) {
					continue
				}
			}
			killOne(pid, syscall.SIGKILL, r.cfg.Timeouts.Kill)
		}
	}
	return h
}

// describe says what a process on the port is, in the fewest words that let a
// reader recognise it: a copy of this service's own binary from somewhere else
// is a very different thing from a stranger, and calling both "not this
// service" — as the first version of this message did — reads as an error when
// it is the common case.
func (r *Runtime) describe(exe, want string) string {
	if exe == "" {
		return "executable unknown"
	}
	switch {
	case sameFile(exe, want):
		return "a copy this command did not launch"
	case filepath.Base(exe) == filepath.Base(want):
		return "an " + filepath.Base(exe) + " from another checkout"
	default:
		return filepath.Base(exe)
	}
}

// termGrace is how long a process is given to leave after SIGTERM. --force
// shortens it: the caller has already decided this process is not going to be
// asked politely.
func (r *Runtime) termGrace(name string) int {
	if r.force {
		return forceGraceSeconds
	}
	return r.cfg.TermTimeout(name)
}

func (r *Runtime) isSelfOrAncestor(pid int) bool {
	return pid == r.selfPID || r.selfAncestors[pid]
}

// sigkillNote explains, in one line, what SIGKILL cost. It is a continuation
// under the service's own line rather than a warning of its own, because it is
// a property of this stop, not a new problem.
func (r *Runtime) sigkillNote(name string) string {
	note := "outlived SIGTERM, so SIGKILL was used"
	if name == Jobserver {
		note += " — that leaves its public.locks lease behind, and the next start waits it out"
	}
	return note
}

// terminateReport SIGTERMs the recorded process group, waits it out, and
// escalates to SIGKILL once. It reports whether the group outlived SIGTERM —
// which is a fact worth knowing, because a SIGKILLed jobserver leaves a lease
// behind that the next start has to wait out.
func (r *Runtime) terminateReport(row *store.LocalService) (bool, error) {
	name := row.Name
	pgid := row.Pgid
	if pgid <= 0 {
		pgid = row.Pid
	}
	grace := time.Duration(r.termGrace(name)) * time.Second

	_ = SignalGroup(pgid, syscall.SIGTERM)

	deadline := time.Now().Add(grace)
	for time.Now().Before(deadline) {
		if !GroupAlive(pgid) {
			return false, nil
		}
		time.Sleep(probeTick)
	}

	_ = SignalGroup(pgid, syscall.SIGKILL)

	deadline = time.Now().Add(time.Duration(r.cfg.Timeouts.Kill) * time.Second)
	for time.Now().Before(deadline) {
		if !GroupAlive(pgid) {
			return true, nil
		}
		time.Sleep(probeTick)
	}
	if GroupAlive(pgid) {
		return true, fmt.Errorf("%s: process group %d survived SIGKILL", name, pgid)
	}
	return true, nil
}

// killOne signals a single process and waits up to grace for it to go. It
// reports whether the process outlived the signal.

// killOne signals a single process and waits up to grace for it to go. It
// reports whether the process outlived the signal.
func killOne(pid int, sig syscall.Signal, graceSeconds int) bool {
	if pid <= 0 {
		return false
	}
	_ = signalPID(pid, sig)
	deadline := time.Now().Add(time.Duration(graceSeconds) * time.Second)
	for time.Now().Before(deadline) {
		if signalPID(pid, 0) != nil {
			return false
		}
		time.Sleep(probeTick)
	}
	return true
}

// clearStopped leaves the row in place with no pid. Keeping it — rather than
// deleting it — is what preserves last_stop_forced, which a later `start
// jobserver` in a different process needs in order to wait out the lease.

// clearStopped leaves the row in place with no pid. Keeping it — rather than
// deleting it — is what preserves last_stop_forced, which a later `start
// jobserver` in a different process needs in order to wait out the lease.
func (r *Runtime) clearStopped(name string, prev *store.LocalService, forced bool) {
	if r.store == nil {
		return
	}
	var row store.LocalService
	if prev != nil {
		row = *prev
	} else {
		// A stop of something we never started still leaves a row: it carries
		// the paths the log and status subcommands read.
		row = store.LocalService{
			Name:       name,
			Bin:        r.cfg.Process(name).Bin,
			BinPath:    r.cfg.BinPath(name),
			ConfigPath: r.cfg.ConfigPath(name),
			LogPath:    r.logPath(name),
		}
		if port, err := r.cfg.PortOf(name); err == nil {
			row.Port = port
		}
	}
	row.Name = name
	row.Pid, row.Pgid, row.ProcStartMS = 0, 0, 0
	row.StartedAt = 0
	row.StoppedAt = time.Now().Unix()
	row.LastStopForced = forced
	row.LastAction = ActionStop
	row.LastError = ""
	if err := r.store.PutLocalService(&row); err != nil {
		r.errf("%s: could not record state: %v", name, err)
	}
}
