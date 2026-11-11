// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"fmt"
	"os"
	"strings"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// ---------------------------------------------------------------------------
// list
// ---------------------------------------------------------------------------

// List reports every named service. It never writes: the stored row is read,
// re-verified against the live process, and reported as it is found. That is
// what lets a model call it freely — and it is why reconciling the database
// happens on the next start or stop, which has to write anyway.
func (r *Runtime) List(names []string) []Result {
	rows, _ := r.listRows()
	out := make([]Result, 0, len(names))
	for _, name := range names {
		out = append(out, r.listOf(name, rows[name]))
	}
	return out
}

func (r *Runtime) listRows() (map[string]*store.LocalService, error) {
	if r.store == nil {
		return map[string]*store.LocalService{}, nil
	}
	rows, err := r.store.ListLocalServices()
	if err != nil {
		return map[string]*store.LocalService{}, err
	}
	return rows, nil
}

func (r *Runtime) listOf(name string, row *store.LocalService) Result {
	res := Result{Service: name, Action: ActionList, Process: ProcUnknown,
		PortS: PortUnknown, Bin: r.cfg.Process(name).Bin,
		Description: r.cfg.Describe(name)}

	// ResolvePort and not PortOf: this is a reading, and a reading has to be
	// able to say that the number beside it is the built-in default rather than
	// anything the service was configured with.
	port, source, perr := r.cfg.ResolvePort(name)
	res.PortSource = source
	if perr == nil {
		res.Port = port
	}

	// Managed: the process we launched is still the one running. Verify matches
	// pid AND start time, so a recycled pid does not pass, and rowIsOurs keeps
	// another checkout's row — same service name, different binary — from
	// passing for ours.
	//
	// hadHandle is checked without Verify on purpose: a row that outlives its
	// process is exactly the state that has to be reported as "crashed".
	res.hadHandle = row != nil && row.Pid > 0 && r.rowIsOurs(name, row)
	managed := res.hadHandle && Verify(handleOf(row))
	if managed {
		res.Managed = true
		res.PID = row.Pid
	}

	switch {
	case perr != nil || port <= 0:
		res.PortS = PortUnknown
	case source == PortSourceDefault:
		// Nothing configured this service to listen on that number, so asking
		// who holds it would attribute whatever happens to be there to this
		// service — a stranger's process reported under our name. The row says
		// "no port" instead, and the number stays visible because it is the one
		// a start or stop would use.
		res.PortS = PortUnknown
	case !PortInUse(port):
		res.PortS = PortFree
	case managed:
		// The common path, and the reason it does not fork: our own process is
		// alive and the port is up, so the listener needs no attribution.
		res.PortS = PortOurs
	default:
		// A service started by hand, or by an older script, has a listener but
		// no row here. Who holds it decides whether it is an unmanaged instance
		// of this service or somebody else's.
		res.PortS, res.PID = r.attributePort(name, port)
	}

	switch {
	case managed:
		res.Process = ProcAlive
	case res.PortS == PortOurs && res.PID > 0:
		// Serving from a process we did not start: alive, but not ours to stop
		// as a group. Both facts are reported.
		res.Process = ProcAlive
	default:
		res.Process = ProcDead
	}

	if res.PID > 0 {
		res.StartedAt = r.processStartedAt(row, res.PID)
		res.BinAge = r.binaryAge(name, row, res.PID)
		res.Update = updateFor(res.BinAge)
	}

	res.Summary, res.Detail = summarize(name, res, r.cfg)
	if info, ok := r.supervisedByName(name); ok {
		r.applySupervisor(&res, info)
	}
	return res
}

// applySupervisor replaces what the rows on disk cannot know with what a
// running supervisor sees.
//
// The rows say what the last command did; the supervisor says what is true
// now. So it is asked last and wins, and for the questions only it can answer:
// whether the service is answering rather than merely alive, how long a backoff
// has left, how many times it has been restarted. A service nobody supervises
// keeps the row's answer, which is why this changes nothing on a machine where
// `compose up` is not running.
func (r *Runtime) applySupervisor(res *Result, info SupervisedProcess) {
	res.Supervised = true
	res.Summary = strings.ToLower(info.State)
	res.Detail = info.Detail
	res.PID = info.PID
	res.Restarts = info.Restarts
	if info.PID > 0 {
		res.Process = ProcAlive
	}
	// Ready is the one thing a state word cannot say: a process can be running
	// and not serving, and "running" would then be the wrong answer.
	if info.Ready {
		res.Summary = StateRunning
	}
	if info.Restarts > 0 {
		restarts := fmt.Sprintf("%d restarts", info.Restarts)
		if res.Detail == "" {
			res.Detail = restarts
		} else {
			res.Detail = res.Detail + " · " + restarts
		}
	}
}

// processStartedAt is when the running process started, in Unix seconds. The
// recorded value is used only when it is about the same pid we are looking at;
// otherwise the kernel is asked, which is the only answer available for a
// process this command did not launch.
func (r *Runtime) processStartedAt(row *store.LocalService, pid int) int64 {
	if row != nil && row.Pid == pid && row.StartedAt > 0 {
		return row.StartedAt
	}
	if ms := ProcessStartMS(pid); ms > 0 {
		return ms / 1000
	}
	return 0
}

// attributePort decides who holds a port we did not start, and returns their
// pid. lsof is the only way to find out, so it runs here and nowhere else.
func (r *Runtime) attributePort(name string, port int) (string, int) {
	pids, err := ListenersOn(port)
	if err != nil || len(pids) == 0 {
		return PortUnknown, 0
	}
	want := r.cfg.BinPath(name)
	for _, pid := range pids {
		if exe, err := ExeOf(pid); err == nil && sameFile(exe, want) {
			return PortOurs, pid
		}
	}
	return PortForeign, pids[0]
}

// binaryAge answers one question — is the running process older than the code —
// and answers "?" when it cannot, never "ok". A table that failed open would
// lie exactly when the answer mattered.
func (r *Runtime) binaryAge(name string, row *store.LocalService, pid int) string {
	bin := r.cfg.BinPath(name)
	st, err := os.Stat(bin)
	if err != nil || st == nil {
		return BinAgeUnknown
	}
	if exe, err := ExeOf(pid); err == nil && exe != "" && !sameFile(exe, bin) {
		return BinAgeOther
	}
	// The recorded start time when we have one; the process's own start time
	// when the process is not one we launched.
	procStart := int64(0)
	if row != nil && row.Pid == pid && row.ProcStartMS > 0 {
		procStart = row.ProcStartMS
	} else {
		procStart = ProcessStartMS(pid)
	}
	if procStart == 0 {
		return BinAgeUnknown
	}
	if st.ModTime().After(time.UnixMilli(procStart)) {
		return BinAgeStale
	}
	return BinAgeOK
}

// updateFor turns the age comparison into the question a reader actually has:
// would starting this service now pick up something newer?
func updateFor(binAge string) string {
	switch binAge {
	case BinAgeOK:
		return UpdateNo
	case BinAgeStale, BinAgeOther:
		return UpdateYes
	default:
		return UpdateUnknown
	}
}

// summarize derives the one-word state the table shows, plus any detail that
// the word cannot carry.
//
// # Why "unmanaged" is its own word
//
// A service whose port is served by this service's own binary, but by a process
// this command did not launch, is neither "running" (we have no handle on it)
// nor "stopped" (it is serving). Calling it stopped would be the most dangerous
// of the available lies: it is up, it holds the port, and the next start would
// have to replace it.
//
// # Why there is no "stale" here
//
// "Running an older build" is the state running plus update=yes. Spelling it as
// a third word would put the same fact in two columns and make the pair
// disagree-able; the columns are the place for it.
func summarize(name string, res Result, cfg *Config) (string, string) {
	switch {
	case res.Managed && res.PortS == PortOurs:
		return StateRunning, ""
	case res.Managed:
		return StateRunning, fmt.Sprintf("up, but nothing is listening on %d yet", res.Port)
	case res.PortS == PortOurs:
		return StateUnmanaged, "not started by this command"
	case res.PortS == PortForeign:
		return StateForeign, "the port is held by another binary"
	case res.hadHandle:
		// This command started a process for the service and it is no longer
		// there, with nobody having stopped it: it died.
		return StateCrashed, "the process this command started is gone"
	}
	if res.PortSource == PortSourceDefault {
		return StateNoPort, fmt.Sprintf("no %s in %s: %d is the built-in default",
			cfg.Process(name).Port, cfg.Short(cfg.ConfigPath(name)), res.Port)
	}
	if _, err := os.Stat(cfg.BinPath(name)); err != nil {
		return StateNoBin, "no binary built yet"
	}
	return StateStopped, ""
}
