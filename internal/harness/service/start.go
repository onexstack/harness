// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// ---------------------------------------------------------------------------
// start
// ---------------------------------------------------------------------------

// Start brings each service up, in start order, and waits for it to serve.
//
// A service already running from the current binary is left alone; one running
// an older build — or a copy from another checkout — is replaced. The
// alternative, refusing because the port is taken, would make `start --build`
// fail on the very service it was asked about.
func (r *Runtime) Start(ctx context.Context, names []string) []Result {
	order, graph := r.startOrder(names)
	r.runEnvCmds(ctx)
	r.fit(order)
	out := make([]Result, 0, len(order))
	for _, name := range order {
		if rep, blocked := r.dependencyBlocked(name, graph); blocked {
			r.show(rep)
			out = append(out, rep.result)
			continue
		}
		rep := r.startOne(ctx, name)
		r.show(rep)
		out = append(out, rep.result)
	}
	return out
}

// runEnvCmds gives the project's `env_cmds` their one run before the first
// service starts, and records what they printed on the catalog so every launch
// below sees it.
//
// It is the same body as the engine's, and deliberately so: `compose start` and
// `compose up` must agree about what environment a service gets, or the same
// catalog would mean two things depending on which verb was typed. The dry run
// does not skip it either — a preview that reported an environment other than
// the one it would produce would be describing something else.
func (r *Runtime) runEnvCmds(ctx context.Context) {
	if len(r.cfg.EnvCmds) == 0 {
		return
	}
	if !r.allowEnvCmds {
		r.errf("%d env_cmds were declared and not run; pass --allow-env-cmds to run them",
			len(r.cfg.EnvCmds))
		return
	}
	values, errs := r.cfg.RunEnvCmds(ctx)
	r.cfg.SetEnvCmdValues(values)
	for _, err := range errs {
		r.errf("env_cmd did not run: %v", err)
	}
}

// launchEnv is everything one service is launched with: the project's half of
// the environment, the process's own, and what the run itself contributes.
//
// It is the supervisor's stack spelled out again here rather than a second
// opinion about it — see the engine's environ(). The two must agree, and the
// only way to be sure they do is to build both out of the same two calls.
func (r *Runtime) launchEnv(name string, p *Process) map[string]string {
	env := r.cfg.ProcessEnv(p)
	for k, v := range RunEnv(name, r.namespace, p.Group) {
		if env == nil {
			env = map[string]string{}
		}
		env[k] = v
	}
	return env
}

// startOrder is the order the services are brought up in.
//
// # Why the graph is built over StartNames and not over the selection
//
// The two orders are the same one, arranged. StartNames is what this command
// has always started in — the catalog order with ox-jobserver moved to one end,
// because its lease makes the order observable — and it is passed to the graph
// as the tie-break, so that services ready at the same moment keep it. A
// catalog that declares no dependencies therefore produces an order
// element-for-element identical to the one it produced before there were any,
// and that is a property of how the graph is built rather than a promise the
// code has to keep.
func (r *Runtime) startOrder(names []string) ([]string, *Graph) {
	order := r.cfg.StartNames(names)
	graph, err := r.cfg.BuildGraph(order)
	if err != nil {
		// Load validates the graph, so this is a catalog assembled by hand. The
		// order it asked for is still the right answer for starting things;
		// what is missing is only the dependency rearrangement.
		return order, nil
	}
	return graph.TopoOrder(), graph
}

// dependencyBlocked waits for everything a service declared it depends on, and
// reports the service as skipped when one of them never arrives.
//
// # Why this is checked here and not by the engine
//
// `compose start` is a sequence of one-shot launches, and what it can honestly
// promise is bounded by that: it can wait for something to be serving, and it
// cannot wait for something to finish, because it does not keep the process it
// launched. Rather than treat those conditions as satisfied — which would make
// a migration look like it had run — the ones this command cannot honour are
// refused, and the message says what can.
func (r *Runtime) dependencyBlocked(name string, graph *Graph) (report, bool) {
	if graph == nil {
		return report{}, false
	}
	for _, dep := range graph.Dependencies(name) {
		cond := graph.Condition(r.cfg, name, dep)
		if err := r.awaitDependency(dep, cond); err != nil {
			return r.dependencySkipped(name, fmt.Sprintf("%s: %v", dep, err)), true
		}
	}
	return report{}, false
}

// awaitDependency waits until a dependency satisfies a condition, or gives up.
func (r *Runtime) awaitDependency(dep, cond string) error {
	switch cond {
	case CondCompleted, CondCompletedSuccessfully:
		return fmt.Errorf("%w: this cannot wait for a process to finish; use `harness compose up`, which supervises it until it does",
			ErrUnsupported)
	}
	if r.dryRun {
		// A dry run starts nothing, so there is nothing to wait for. The
		// condition above is still checked under one, because "this command
		// cannot honour that" is a fact about the catalog rather than about
		// this run, and it is the sort of thing a dry run exists to find.
		return nil
	}

	budget := time.Duration(r.cfg.HealthTimeout(dep)) * time.Second
	deadline := time.Now().Add(budget)
	for time.Now().Before(deadline) {
		if r.dependencyReady(dep, cond) {
			return nil
		}
		time.Sleep(probeTick)
	}
	return fmt.Errorf("did not become %s within %s", ConditionName(cond), budget)
}

// dependencyReady is one look at whether a dependency satisfies a condition.
func (r *Runtime) dependencyReady(dep, cond string) bool {
	p := r.cfg.Process(dep)
	if p == nil {
		return false
	}
	if cond == CondLogReady {
		return p.ReadyLogLine != "" && logContains(r.logPath(dep), p.ReadyLogLine)
	}

	port, err := r.cfg.PortOf(dep)
	if err != nil {
		return false
	}
	if cond == CondStarted {
		return PortInUse(port)
	}
	// Healthy. A service that declared no readiness signal is healthy when it
	// is there, which is the same rule the start path applies to it.
	switch {
	case p.ReadinessProbe != nil:
		return ProbeSatisfied(context.Background(), p.ReadinessProbe,
			ProbeTarget{Port: port, ShellArgs: r.cfg.ShellArgv()}) == nil
	case p.ReadyLogLine != "":
		return logContains(r.logPath(dep), p.ReadyLogLine)
	default:
		return PortInUse(port)
	}
}

// dependencySkipped is the result for a service that was never started because
// what it needs never arrived.
func (r *Runtime) dependencySkipped(name, why string) report {
	res := Result{
		Service: name, Action: ActionStart, Failed: true,
		Summary: StateSkipped, Detail: why, Cause: CauseDependency,
	}
	r.record(name, ActionStart, "skipped", 0, why, time.Now())
	return report{result: res, reason: why}
}

func (r *Runtime) startOne(ctx context.Context, name string) report {
	started := time.Now()
	res := Result{Service: name, Action: ActionStart}
	rep := report{result: res}
	fail := func(cause string, err error) report {
		res.Failed, res.Summary, res.Detail, res.Cause = true, StateFailed, err.Error(), cause
		rep.result = res
		rep.reason = err.Error()
		r.record(name, ActionStart, "failed", 0, err.Error(), started)
		return rep
	}

	row, _ := r.getRow(name)
	bin := r.cfg.BinPath(name)
	if _, err := os.Stat(bin); err != nil {
		return fail(CauseNoBinary, fmt.Errorf("%w: %s", ErrNoBinary, r.cfg.Short(bin)))
	}
	// A process that declared `config: none` has no file to be missing.
	cfgPath := r.cfg.ConfigPath(name)
	if cfgPath != "" {
		if _, err := os.Stat(cfgPath); err != nil {
			return fail(CauseNoConfig, fmt.Errorf("%w: %s", ErrNoConfig, r.cfg.Short(cfgPath)))
		}
	}
	port, err := r.cfg.PortOf(name)
	if err != nil {
		return fail(CauseNoConfig, err)
	}
	res.Port = port
	res.Bin = r.cfg.Process(name).Bin
	rep.result = res

	// Already up from the current binary? Then there is nothing to do, and
	// replacing it would be a restart nobody asked for.
	if row != nil && row.Pid > 0 && r.rowIsOurs(name, row) && Verify(handleOf(row)) && r.isCurrent(row, bin) {
		return rep.skipped(row.Pid, res)
	}

	// The same check for a process this command did not launch. Without it, a
	// service started by hand — or by the older script — would be torn down and
	// rebuilt on every `start`, which is the opposite of what "make sure it is
	// up" means.
	if pid, ok := r.unmanagedCurrent(name, port); ok {
		return rep.skipped(pid, res)
	}

	// The dry run has to come before anything that can signal a process: a
	// preview that stops the thing it was describing is worse than no preview.
	if r.dryRun {
		res.Summary, rep.planned = StatePlanned, true
		if PortInUse(port) {
			rep.reason = fmt.Sprintf("would replace whatever holds %d, then launch %s", port, r.cfg.Short(bin))
		} else {
			rep.reason = fmt.Sprintf("would launch %s --config %s", r.cfg.Short(bin), r.cfg.Short(cfgPath))
		}
		res.Detail = rep.reason
		rep.result = res
		return rep
	}

	// Something is there but it is not the current binary — or it is a copy
	// from another checkout. Replace it.
	if PortInUse(port) {
		replaced, ok := r.stopForReplace(name, port)
		if !ok {
			return fail(CausePortHeld, fmt.Errorf("%w: %d (stop it first: harness compose stop --force %s)",
				ErrPortHeld, port, name))
		}
		rep.replaced = replaced
	}

	if err := r.awaitLease(name, row); err != nil {
		return fail(CauseLaunch, err)
	}

	logPath := r.logPath(name)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return fail(CauseLaunch, err)
	}
	home, _ := os.UserHomeDir()
	svc := r.cfg.Process(name)
	h, err := Launch(LaunchSpec{
		BinPath:    bin,
		ConfigPath: cfgPath,
		LogPath:    logPath,
		Dir:        home,
		Args:       svc.Args,
		Env:        r.launchEnv(name, svc),
	})
	if err != nil {
		return fail(CauseLaunch, err)
	}
	if h.StartTimeMS == 0 {
		rep.notes = append(rep.notes, "its start time could not be read, so a later status may not recognise it")
	}

	budget := r.cfg.HealthTimeout(name)
	if err := r.WaitReady(name, time.Duration(budget)*time.Second); err != nil {
		// The log is the only place the reason a service refused to come up
		// will be, so it is shown where the failure is, not left for a second
		// command.
		r.errf("%s: last 30 lines of %s:", name, r.cfg.Short(logPath))
		writeTail(r.errOut, logPath, 30)
		rep.notes = append(rep.notes, "a service started on its own still needs what it talks to at startup: iam serves the JWKS the other apiservers fetch — start it too")
		r.abandonLaunch(name, h, started)
		return fail(CauseUnhealthy, err)
	}

	res.Process, res.PortS, res.BinAge, res.Summary = ProcAlive, PortOurs, BinAgeOK, StateRunning
	res.PID, res.StartedAt = h.Pid, time.Now().Unix()
	rep.result, rep.newPid = res, h.Pid
	r.saveRunning(name, row, h, port, cfgPath, logPath, bin)
	r.record(name, ActionStart, "ok", h.Pid, "", started)
	return rep
}

// abandonLaunch takes back a start that never became ready.
//
// # Why the process is ended rather than left running
//
// A service that is up and not serving is worse than one that is down. It holds
// its port, so the next start collides with it; it holds whatever it opened on
// the way up; and a status check reports it as something nobody manages — true,
// and the least useful thing a reader could be told. Ending it costs nothing
// that was worth keeping: the log tail has already been printed.
//
// The row is written as a stop rather than left absent, because a forced kill
// is the machine's only record that a lock the service took may still be held.
// For jobserver that is the difference between the next start waiting twelve
// seconds and the next start coming up healthy while syncing nothing.
func (r *Runtime) abandonLaunch(name string, h Handle, started time.Time) {
	if !stillOurs(h) {
		// Already gone. There is nothing to take back, and signalling a process
		// group whose number now belongs to someone else would be worse than
		// leaving it.
		return
	}

	_ = SignalGroup(h.Pgid, sigTerm())
	deadline := time.Now().Add(time.Duration(r.cfg.TermTimeout(name)) * time.Second)
	for time.Now().Before(deadline) && GroupAlive(h.Pgid) {
		time.Sleep(probeTick)
	}

	forced := false
	if GroupAlive(h.Pgid) {
		forced = true
		_ = SignalGroup(h.Pgid, sigKill())
		killDeadline := time.Now().Add(time.Duration(r.cfg.Timeouts.Kill) * time.Second)
		for time.Now().Before(killDeadline) && GroupAlive(h.Pgid) {
			time.Sleep(probeTick)
		}
	}

	detail := "stopped: it did not become ready"
	if forced {
		detail = "killed: it did not become ready and would not stop"
	}
	prev, _ := r.getRow(name)
	r.clearStopped(name, prev, forced)
	r.record(name, ActionStart, "failed", h.Pid, detail, started)
}

// stillOurs reports whether a handle from a launch a moment ago still describes
// the process it started.
//
// It is the identity half of Verify without the executable comparison, and the
// difference matters here: a service whose binary is a script reports its
// interpreter as its executable, so Verify would answer "not ours" for a
// process that is unmistakably ours and leave it running. The (pid, start time)
// pair is the part that cannot be forged by reuse, which is the question being
// asked.
func stillOurs(h Handle) bool {
	if h.Pid <= 0 {
		return false
	}
	if h.StartTimeMS == 0 {
		// The start time could not be read when it was launched. Assuming it is
		// ours is right for a process we started microseconds ago, and the
		// alternative is abandoning it.
		return true
	}
	return ProcessStartMS(h.Pid) == h.StartTimeMS
}

// skipped is the start that did nothing because there was nothing to do.
func (rep report) skipped(pid int, res Result) report {
	res.Process, res.PortS, res.BinAge, res.Summary = ProcAlive, PortOurs, BinAgeOK, StateRunning
	res.PID = pid
	res.Detail = fmt.Sprintf("left alone: pid %d already serves from the current binary", pid)
	rep.result = res
	rep.skip = fmt.Sprintf("already up from the current binary (pid %d)", pid)
	return rep
}

// unmanagedCurrent finds a listener on the port that is this service's binary
// and is not older than that binary. It is the old script's service_is_current,
// which looked at the process holding the port rather than at a record of our
// own — which is the only thing that can answer for a service this command did
// not start.

// unmanagedCurrent finds a listener on the port that is this service's binary
// and is not older than that binary. It is the old script's service_is_current,
// which looked at the process holding the port rather than at a record of our
// own — which is the only thing that can answer for a service this command did
// not start.
func (r *Runtime) unmanagedCurrent(name string, port int) (int, bool) {
	bin := r.cfg.BinPath(name)
	st, err := os.Stat(bin)
	if err != nil {
		return 0, false
	}
	pids, err := ListenersOn(port)
	if err != nil {
		return 0, false
	}
	for _, pid := range pids {
		exe, err := ExeOf(pid)
		if err != nil || !sameFile(exe, bin) {
			continue
		}
		start := ProcessStartMS(pid)
		if start == 0 {
			continue
		}
		if !st.ModTime().After(time.UnixMilli(start)) {
			return pid, true
		}
	}
	return 0, false
}

// isCurrent reports whether the running process predates a newer build of its
// own binary — the old script's service_is_current.

// isCurrent reports whether the running process predates a newer build of its
// own binary — the old script's service_is_current.
func (r *Runtime) isCurrent(row *store.LocalService, bin string) bool {
	st, err := os.Stat(bin)
	if err != nil || row == nil || row.ProcStartMS == 0 {
		return false
	}
	return !st.ModTime().After(time.UnixMilli(row.ProcStartMS))
}

// stopForReplace stops whatever holds the port when the holder is this
// service's own binary. It returns the pid it displaced, and whether the port
// is now free. A foreign holder is never signalled: --force is how a caller
// says they want that, and it reaches the port through the stop verb.
func (r *Runtime) stopForReplace(name string, port int) (int, bool) {
	pids, err := ListenersOn(port)
	if err != nil || len(pids) == 0 {
		return 0, false
	}
	want := r.cfg.BinPath(name)
	ours := 0
	for _, pid := range pids {
		if exe, err := ExeOf(pid); err == nil && sameFile(exe, want) {
			ours = pid
			break
		}
	}
	if ours == 0 {
		return 0, false
	}
	row, _ := r.getRow(name)
	if row != nil && row.Pid > 0 && r.rowIsOurs(name, row) && Verify(handleOf(row)) {
		_, _ = r.terminateReport(row)
	} else {
		r.stopPortHolders(name, port)
	}
	return ours, !PortInUse(port)
}

// awaitLease waits out jobserver's public.locks lease when a previous stop had
// to SIGKILL it. The wait is bounded by the recorded stop time, so a stop that
// happened long ago costs nothing.
//
// # Where "the previous stop" is looked up
//
// The lease belongs to the machine, not to the namespace doing the starting: it
// lives in a backend every checkout shares. So when the caller supplied a Lease
// — which a run that can span namespaces always does — its answer is the one
// that counts, and this namespace's own row is not consulted at all. Falling
// back to the row is for the single-namespace case and for tests, where the two
// are the same question.
//
// What the machine's answer means: the lock is held by whoever last touched it,
// so the most recent stop decides. If that stop was clean, the lock was
// released and there is nothing to wait for, whatever an earlier forced stop
// left behind.
func (r *Runtime) awaitLease(name string, row *store.LocalService) error {
	if name != Jobserver {
		return nil
	}
	var forced bool
	var stoppedAt int64
	if r.lease != nil {
		forced, stoppedAt = r.lease.LastForcedStop(name)
	} else if row != nil {
		forced, stoppedAt = row.LastStopForced, row.StoppedAt
	}
	if !forced || stoppedAt == 0 {
		return nil
	}
	wait := time.Duration(r.cfg.LeaseWait(name)) * time.Second
	elapsed := time.Since(time.Unix(stoppedAt, 0))
	if elapsed >= wait {
		return nil
	}
	remaining := wait - elapsed
	r.errf("%s: the previous stop needed SIGKILL; waiting %s for the public.locks lease to expire", name, remaining.Round(time.Second))
	time.Sleep(remaining)
	return nil
}

// saveRunning records the state row for a service we just launched. last_action
// and last_error are cleared; the forced-stop flag is cleared too, because a
// fresh process has no lease to wait out.

// saveRunning records the state row for a service we just launched. last_action
// and last_error are cleared; the forced-stop flag is cleared too, because a
// fresh process has no lease to wait out.
func (r *Runtime) saveRunning(name string, prev *store.LocalService, h Handle, port int, cfgPath, logPath, bin string) {
	if r.store == nil {
		return
	}
	row := &store.LocalService{
		Name:        name,
		Bin:         r.cfg.Process(name).Bin,
		BinPath:     bin,
		ConfigPath:  cfgPath,
		LogPath:     logPath,
		Port:        port,
		Pid:         h.Pid,
		Pgid:        h.Pgid,
		ProcStartMS: h.StartTimeMS,
		StartedAt:   time.Now().Unix(),
	}
	if st, err := os.Stat(bin); err == nil {
		row.BinMtime = st.ModTime().Unix()
	}
	if prev != nil {
		row.StoppedAt = prev.StoppedAt
	}
	if err := r.store.PutLocalService(row); err != nil {
		r.errf("%s: could not record state: %v", name, err)
	}
}
