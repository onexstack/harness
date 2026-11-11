// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// errVanished is the exit of a process that was gone before its exit could be
// observed — an adopted one, or one whose signal was not ours to wait for.
var errVanished = errors.New("the process is gone")

// tick bounds how long a change can go unnoticed.
//
// # Why the state machine is stepped rather than blocking
//
// Every wait a process does — for a dependency, for readiness, for a backoff,
// for a signal to be honoured — is expressed as "look again next tick" rather
// than as a blocking call. The alternative is a goroutine parked inside a
// forty-five second readiness wait that cannot hear a stop, and the machinery
// needed to interrupt it: a cancel channel per wait, checked at every return
// point, which is exactly the sort of thing that is right in the three places
// somebody thought of and wrong in the fourth.
//
// A hundred milliseconds is the price. It is invisible next to the poll
// interval the log follower already has, and it makes every step of the
// machine something a test can ask for by name.
const tick = 100 * time.Millisecond

// commandKind is what a process is being asked to do.
type commandKind int

const (
	// cmdStop takes a process down and leaves it down.
	cmdStop commandKind = iota
	// cmdRestart takes it down and brings it back, unless something else has
	// said otherwise in the meantime.
	cmdRestart
)

type command struct {
	kind   commandKind
	reason string
	// automatic says the supervisor decided this rather than a person. It is
	// what a restart caused by a file changing is, and what keeps that restart
	// from reasserting that the service is wanted up.
	automatic bool
	reply     chan error
}

// exitNotice is one attempt ending, tagged with the attempt it belongs to.
//
// The tag is what makes a stale notice harmless. An attempt that was killed for
// a restart reports its exit a moment after the next attempt has already
// started, and without the tag that notice would look like the new attempt
// failing immediately.
type exitNotice struct {
	gen  int64
	exit Exit
}

// termination says why a process is being taken down, which decides where it
// lands when it is gone.
type termination int

const (
	termNone termination = iota
	// termStop is a stop that was asked for: the process ends up Stopped.
	termStop
	// termRestart is a restart the supervisor decided on, because readiness or
	// liveness said the process was no longer working. The restart policy and
	// its budget apply to these, because they are the ones that happen by
	// themselves.
	termRestart
	// termManual is a restart somebody asked for. It is kept apart from
	// termRestart because the policy is about what happens when nobody is
	// watching: a hand restart is watching, and a service whose policy is
	// `no` still has to be restartable by the person who just pressed the key.
	termManual
	// termWatch is a restart the supervisor decided on because a watched file
	// changed. It is kept apart from termManual because a person asking for a
	// restart is also saying the service is wanted up, and a file changing says
	// nothing of the sort: a service somebody stopped must not come back
	// because a config file was touched.
	termWatch
)

// proc supervises one process.
type proc struct {
	eng  *Engine
	name string
	def  *service.Process

	ctx    context.Context
	cancel context.CancelFunc

	cmds    chan command
	exits   chan exitNotice
	done    chan struct{}
	settled chan struct{}

	mu sync.Mutex
	st procState

	// Everything below is owned by the goroutine in loop and is never touched
	// from outside it. That is what lets the state machine be written as plain
	// sequential code with no locks around the parts that change together.
	run         Running
	gen         int64
	launchAt    time.Time
	phaseEnds   time.Time
	backoffAt   time.Time
	backoffFor  time.Duration
	attempts    int
	epoch       int64
	terminating termination
	readiness   *probeSchedule
	liveness    *probeSchedule
	// sched, when set, is what makes this a process that runs on a timer rather
	// than one that is wanted up.
	sched           *schedule
	stopFollower    context.CancelFunc
	followerStarted bool
	settleOnce      sync.Once
	// detached is set when the caller wants this process left running. It is
	// atomic because the supervisor reads it from its own goroutine while
	// another one sets it.
	detached atomic.Bool
	// paused is set while the process is stopped (SIGSTOP) by request, and while
	// it is set nothing supervises it: see Engine.Pause. Atomic for the same
	// reason detached is.
	paused atomic.Bool
}

// procState is what an outsider can see of a process.
type procState struct {
	State      State
	Ready      bool
	Restarts   int
	Generation int64
	PID        int
	Detail     string
	Exit       Exit
	HasExit    bool
	Since      time.Time
	StartedAt  time.Time
	ReadyAt    time.Time
}

func newProc(eng *Engine, name string) *proc {
	ctx, cancel := context.WithCancel(eng.ctx)
	def := eng.cfg.Process(name)
	p := &proc{
		eng:     eng,
		name:    name,
		def:     def,
		ctx:     ctx,
		cancel:  cancel,
		cmds:    make(chan command, 8),
		exits:   make(chan exitNotice, 8),
		done:    make(chan struct{}),
		settled: make(chan struct{}),
		st:      procState{State: StatePending, Since: time.Now()},
	}
	if def.ReadinessProbe != nil {
		p.readiness = newProbeSchedule(def.ReadinessProbe)
	}
	if def.LivenessProbe != nil {
		p.liveness = newProbeSchedule(def.LivenessProbe)
	}
	if sched, err := newSchedule(def.Schedule); err == nil && sched != nil {
		// Through setState and not by assignment: this is the state the process
		// starts in, and it is also what tells a waiting `Start` that there is
		// nothing more to wait for. Assigning the field directly would leave
		// the wait open until the first run started, which is a start-up that
		// blocks for however long the schedule says.
		//
		// The error case is a catalog assembled without validation, which
		// rejects an unparseable schedule; leaving the process to run
		// immediately is then the least surprising of the options.
		p.sched = sched
		p.setState(StateScheduled, "waiting for its first run")
	}
	return p
}

// snapshot copies the current state out.
func (p *proc) snapshot() procState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.st
}

// setState records a transition and tells everyone.
//
// An illegal transition is a bug in this file rather than in a catalog, so it
// is not defended against: the table in state.go is what a reader checks the
// machine against, and a silent reordering of it would be worse than a state
// that looks wrong.
func (p *proc) setState(to State, detail string) {
	p.mu.Lock()
	from := p.st.State
	p.st.State = to
	p.st.Since = time.Now()
	if detail != "" {
		p.st.Detail = detail
	}
	if to.Terminal() || to == StateRunning || to == StateScheduled || to == StateRestarting {
		p.settleOnce.Do(func() { close(p.settled) })
	}
	p.mu.Unlock()

	p.eng.bus.publish(Event{
		Kind: EventState, Process: p.name, From: from, To: to,
		Ready: p.st.Ready, Restarts: p.st.Restarts, Detail: detail,
	})
	p.persist()
}

// setReady records the readiness verdict, which is a field rather than a state.
func (p *proc) setReady(ready bool) {
	p.mu.Lock()
	p.st.Ready = ready
	if ready && p.st.ReadyAt.IsZero() {
		p.st.ReadyAt = time.Now()
	}
	p.mu.Unlock()
	p.persist()
}

func (p *proc) loop() {
	defer close(p.done)
	t := time.NewTicker(tick)
	defer t.Stop()

	for {
		select {
		case <-p.ctx.Done():
			p.hardStop()
			return
		case c := <-p.cmds:
			p.handle(c)
		case n := <-p.exits:
			p.onExit(n)
		case <-t.C:
			p.step()
		}
	}
}

// handle deals with a command.
func (p *proc) handle(c command) {
	var err error
	switch c.kind {
	case cmdStop:
		err = p.takeDown(termStop, c.reason)
	case cmdRestart:
		why := termManual
		if c.automatic {
			// A file changed. Nothing about that says the service is wanted.
			why = termWatch
		} else {
			// A person asked, which also says the service is wanted up — and
			// that is what the intent column records, so it is set before the
			// command is carried out. Without this, restarting something that
			// had been stopped would be stood down by the very stop it is
			// undoing: the intent would still say "down", and the attempt epoch
			// this supervisor remembers would still be the one that stop moved.
			p.eng.markRunning(p.name)
			p.epoch = p.eng.epochOf(p.name)
		}
		err = p.takeDown(why, c.reason)
	}
	if c.reply != nil {
		c.reply <- err
	}
}

// takeDown asks the process to stop, or records that it should never come back.
func (p *proc) takeDown(why termination, reason string) error {
	if reason != "" {
		p.setDetail(reason)
	}
	switch p.st.State {
	case StateRunning, StateLaunching:
		p.terminating = why
		p.beginTerminating()
	case StatePending, StateRestarting, StateScheduled:
		// Not running, and about to be: this is the window a stop has to be
		// able to reach, and the reason the intent is written to the database
		// rather than kept here.
		if why == termStop {
			p.setReady(false)
			p.setState(StateStopped, "")
		}
	case StateCompleted, StateSkipped, StateError, StateStopped:
		// A restart somebody asked for, of something that is down, is a start:
		// there is nothing to take down, and doing nothing would make the
		// request look broken.
		if why == termManual {
			p.beginRestart(p.why())
			// Straight away, because there is no failed incarnation to back off
			// from — the process was already gone before this was asked for.
			p.backoffAt = time.Now()
			return nil
		}
		// A stop leaves a finished process alone, and finished is an outcome
		// rather than a position: one that failed and then had a stop aimed at
		// it did not stop, it failed, and rewriting that to "stopped" throws
		// away the only account of why. The intent is what decides whether it
		// comes back, and the intent has already been recorded.
	default:
		// Terminating: already on its way down. A stop that arrives here only
		// needs the destination changed, which this has just done.
	}
	return nil
}

// beginTerminating signals the process group and starts the clock on the
// SIGKILL that follows.
func (p *proc) beginTerminating() {
	// A paused process is continued first, and this is not a courtesy: signals
	// to a stopped process are not delivered until it is continued, so a stop
	// that did not do this would sit out its whole grace period and end in
	// SIGKILL — the one outcome the grace period exists to avoid. The pause is
	// over either way, because the process is going away.
	if p.paused.Swap(false) && p.run != nil {
		_ = p.run.Signal(sigCont())
	}
	// A configured stop command replaces the signal rather than preceding it.
	// A service that has a way to be asked to stop has been asked; sending
	// SIGTERM afterwards would be a second way it did not ask for, and for a
	// service whose stop command is what releases a lock, the signal could land
	// while it is still shutting down.
	if cmd := strings.TrimSpace(p.def.Shutdown.Command); cmd != "" {
		p.runShutdownCommand(cmd)
	} else if p.run != nil {
		if err := p.run.Signal(sigOf(p.def.Shutdown.Signal)); err != nil {
			// Already gone, or never signalable. Either way the exit notice is
			// what moves this on.
			p.eng.note(p.name, fmt.Sprintf("could not signal the process group: %v", err))
		}
	}
	p.phaseEnds = time.Now().Add(p.termGrace())
	p.setState(StateTerminating, p.detailForTerminating())
}

// runShutdownCommand runs the one command a catalog may name as the way to stop
// a service.
//
// It is not allowed to hang the shutdown: the same grace that bounds the signal
// bounds this, and a command that fails is reported rather than swallowed —
// a stop that did not work is exactly what a reader needs told.
func (p *proc) runShutdownCommand(command string) {
	ctx, cancel := context.WithTimeout(p.ctx, p.termGrace())
	defer cancel()

	argv := p.eng.cfg.ShellArgv()
	cmd := exec.CommandContext(ctx, argv[0], append(argv[1:], command)...)
	cmd.Dir = p.workingDir()
	cmd.Env = p.environ()
	out, err := cmd.CombinedOutput()
	switch {
	case ctx.Err() != nil:
		p.eng.note(p.name, fmt.Sprintf("the shutdown command did not finish within %s", p.termGrace()))
	case err != nil:
		p.eng.note(p.name, fmt.Sprintf("the shutdown command failed: %v: %s", err, oneLine(out)))
	default:
		p.eng.note(p.name, "ran the shutdown command")
	}
}

// oneLine is a command's output cut to one line, for the message about its
// failure: the rest of it is in the log, and a message that wraps is a message
// nobody reads.
func oneLine(out []byte) string {
	s := strings.TrimSpace(string(out))
	if s == "" {
		return "(no output)"
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}

// detailForTerminating says what is happening without discarding why.
//
// The reason a process is being taken down is the most useful thing on the
// line, and "restarting" on its own would replace it at the moment a reader
// wants it most — the transition is the consequence, not the explanation.
func (p *proc) detailForTerminating() string {
	what := "stopping"
	if p.terminating != termStop {
		what = "restarting"
	}
	if why := p.why(); why != "" {
		return why + "; " + what
	}
	return what
}

func (p *proc) termGrace() time.Duration {
	s := p.def.Shutdown.TimeoutSeconds
	if s <= 0 {
		s = p.eng.cfg.TermTimeout(p.name)
	}
	return time.Duration(s) * time.Second
}

// markSuccess says whether an exit counted as this process working.
//
// A process that could not be observed to a conclusion never succeeded,
// whatever its code says: there is no code.
func (p *proc) markSuccess(e Exit) Exit {
	e.Success = e.Err == nil && p.def.Succeeded(e.Code)
	return e
}

// onExit folds an attempt's end into the state machine.
func (p *proc) onExit(n exitNotice) {
	// Deferred so that it sees whatever state this exit led to, whichever of
	// the paths below produced it.
	defer p.maybeEndProject()

	if n.gen != p.gen {
		return // an echo of an attempt that has already been replaced
	}
	p.run = nil
	uptime := time.Since(p.launchAt)
	// Stamped here, once, where the process's success codes are at hand: every
	// question about this exit downstream — the restart policy, the readiness
	// verdict, the line a reader sees — then answers the same way.
	n.exit = p.markSuccess(n.exit)

	p.mu.Lock()
	p.st.Exit = n.exit
	p.st.HasExit = true
	p.st.PID = 0
	restarts := p.st.Restarts
	p.mu.Unlock()

	p.setReady(false)

	// A process that was taken down on purpose is not a failure, whatever it
	// exited with: the exit code of a service told to stop is a fact about how
	// it stops, not about whether it worked.
	switch p.terminating {
	case termStop:
		p.terminating = termNone
		p.setDetail("")
		p.setState(StateStopped, "stopped")
		return
	case termManual, termWatch:
		p.terminating = termNone
		p.beginRestart(p.why())
		return
	case termRestart:
		p.terminating = termNone
		p.scheduleRestart(n.exit, uptime, restarts)
		return
	}

	if p.stoppedElsewhere() {
		p.setState(StateStopped, "stopped")
		return
	}
	if p.sched != nil {
		p.endScheduledRun(n.exit, uptime, restarts)
		return
	}
	p.scheduleRestart(n.exit, uptime, restarts)
}

// endScheduledRun decides what a finished scheduled run means.
//
// # Why the policy is not consulted first
//
// A scheduled process already has an answer to "when does this run again": its
// timer. So a run that ends goes back to waiting, and the restart policy only
// says whether a *failed* run is retried inside the round before that happens —
// which is what `restart: on_failure` means for something that runs on a
// schedule rather than continuously. The restart budget is per round, so it is
// cleared on the way out.
func (p *proc) endScheduledRun(exit Exit, uptime time.Duration, restarts int) {
	outcome := "the last run finished"
	if exit.Failed() {
		outcome = "the last run failed: " + exit.String()
	}

	if !p.retriesInRound(exit) {
		p.clearRestarts()
		p.setState(StateScheduled, outcome)
		return
	}
	d := Decide(p.def.Restart, exit, restarts, p.def.MaxRestarts, uptime, p.successWindow())
	if !d.Restart {
		p.clearRestarts()
		p.setState(StateScheduled, outcome+"; "+d.Reason)
		return
	}
	p.beginRestart(outcome)
}

// retriesInRound reports whether a failed run is retried before the next tick
// rather than left for it. It is what the restart policy means here, and the
// one policy validation refuses to combine with a schedule is `always`.
func (p *proc) retriesInRound(exit Exit) bool {
	if !exit.Failed() {
		return false
	}
	switch p.def.Restart {
	case service.RestartOnFailure, service.RestartExitOnFailure:
		return true
	default:
		return false
	}
}

func (p *proc) clearRestarts() {
	p.mu.Lock()
	p.st.Restarts = 0
	p.mu.Unlock()
}

// awaitLease waits out a lock that a previous forced stop left held.
//
// # Why a supervisor has to do this and a one-shot command does too
//
// ox-jobserver takes a lease in public.locks that survives a SIGKILL, because a
// killed process cannot release what it holds. So a start too soon after a
// forced stop produces a jobserver that is running, ready by its own /healthz
// and syncing nothing — the failure the wait exists to prevent. It is the same
// wait `compose start` does, and it is here for the same reason.
//
// It is a no-op for every process that declares no lease, and once the window
// has passed it costs one read.
func (p *proc) awaitLease() bool {
	if p.def.Lease == nil || p.eng.lease == nil {
		return true
	}
	forced, stoppedAt := p.eng.lease.LastForcedStop(p.name)
	if !forced || stoppedAt == 0 {
		return true
	}
	until := time.Unix(stoppedAt, 0).Add(time.Duration(p.eng.cfg.LeaseWait(p.name)) * time.Second)
	remaining := time.Until(until)
	if remaining <= 0 {
		return true
	}

	p.eng.note(p.name, fmt.Sprintf("waiting %s for a lock the last stop left held",
		remaining.Round(time.Second)))
	t := time.NewTimer(remaining)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-p.ctx.Done():
		return false
	}
}

// maybeEndProject ends the run when the catalog said this process decides it.
//
// Only a process that has actually arrived somewhere counts: one that is on its
// way back through a restart has not ended, and a project that shut down every
// time a service hiccuped would be a project that could not recover.
func (p *proc) maybeEndProject() {
	s := p.snapshot()
	if !s.State.Terminal() {
		return
	}
	switch {
	case p.def.ExitOnEnd:
		p.eng.requestShutdown(fmt.Sprintf("%s ended (%s)", p.name, strings.ToLower(string(s.State))))
	case p.def.ExitOnSkipped && s.State == StateSkipped:
		p.eng.requestShutdown(fmt.Sprintf("%s was skipped", p.name))
	}
}

// scheduleRestart applies the restart policy to an exit that nobody asked for.
func (p *proc) scheduleRestart(exit Exit, uptime time.Duration, restarts int) {
	d := Decide(p.def.Restart, exit, restarts, p.def.MaxRestarts, uptime, p.successWindow())
	// What the policy decided is worth saying, but not at the price of what
	// happened: "restart is off" alone leaves a reader without the failure that
	// made the question worth asking.
	detail := p.why()
	if detail == "" {
		detail = d.Reason
	} else {
		detail = detail + "; " + d.Reason
	}

	if d.Shutdown {
		p.setState(StateError, detail)
		p.eng.requestShutdown(fmt.Sprintf("%s %s", p.name, d.Reason))
		return
	}
	if !d.Restart {
		if exit.Failed() {
			p.setState(StateError, detail)
		} else {
			p.setState(StateCompleted, detail)
		}
		return
	}

	p.beginRestart(detail)
}

// beginRestart parks the process in its backoff before the next attempt.
//
// The backoff applies to a restart somebody asked for as much as to one the
// policy decided on: a key held down should not be able to start the same
// process as fast as the machine will allow, and the wait is what a reader sees
// on the row either way.
func (p *proc) beginRestart(why string) {
	p.mu.Lock()
	p.st.Restarts++
	restarts := p.st.Restarts
	p.mu.Unlock()

	p.backoffFor = BackoffFor(p.def.BackoffSeconds, p.def.BackoffFactor, p.def.BackoffCapSeconds).Next(restarts - 1)
	p.backoffAt = time.Now().Add(p.backoffFor)
	p.setState(StateRestarting, fmt.Sprintf("%s; retrying in %s", why, p.backoffFor.Round(time.Millisecond)))
}

// why is what this attempt's detail says so far.
func (p *proc) why() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.st.Detail
}

// successWindow is how long an attempt has to last to count as recovered. It is
// derived from the backoff cap so that a service whose backoff has stopped
// growing is also one whose stability is judged on a longer view.
func (p *proc) successWindow() time.Duration {
	w := 2 * p.def.BackoffCapSeconds
	if w < 60 {
		w = 60
	}
	return time.Duration(w) * time.Second
}

// step advances the machine. It is called on every tick and is where every
// transition that is not caused by an event happens.
func (p *proc) step() {
	now := time.Now()
	switch p.st.State {
	case StatePending:
		p.stepPending(now)
	case StateLaunching:
		p.stepLaunching(now)
	case StateRunning:
		p.stepRunning(now)
	case StateRestarting:
		p.stepRestarting(now)
	case StateTerminating:
		p.stepTerminating(now)
	case StateScheduled:
		p.stepScheduled(now)
	case StateStopped, StateCompleted, StateSkipped, StateError:
		// Nothing to advance. A process that has finished is held until
		// something asks it to move, which is what makes `up` able to report the
		// state instead of racing to read it before it changes.
	}
}

// stepScheduled waits for the next run.
//
// Nothing else happens in this state: a scheduled process is not supervised
// differently from any other while it runs, and between runs there is nothing
// to watch.
func (p *proc) stepScheduled(now time.Time) {
	if p.sched == nil || !p.sched.due(now) {
		return
	}
	p.setState(StatePending, "running on its schedule")
}

func (p *proc) stepPending(now time.Time) {
	// --no-deps: the caller asked for these processes and nothing else, so the
	// edges they declared are not a reason to wait. It is what starting one
	// service against whatever is already running requires — the dependency is
	// there, it just is not being started by this supervisor.
	if !p.eng.noDeps {
		if ok, why := p.dependenciesMet(); !ok {
			if why != "" {
				p.setDetail(why)
				p.setState(StateSkipped, why)
			}
			return
		}
	}
	if p.stoppedElsewhere() {
		p.setState(StateStopped, "stopped")
		return
	}
	p.launch(now)
}

// dependenciesMet reports whether everything this process declared it depends on
// is ready, and why not when it never will be.
func (p *proc) dependenciesMet() (bool, string) {
	for dep, edge := range p.def.DependsOn {
		if !p.eng.has(dep) {
			// Outside the selection. BuildGraph leaves such an edge out, and
			// waiting on a process nobody is going to start is waiting forever.
			continue
		}
		cond := service.CondStarted
		if edge != nil && edge.Condition != "" {
			cond = edge.Condition
		}
		target := p.eng.targetOf(dep)
		if Satisfied(cond, target) {
			continue
		}
		if Impossible(cond, target) {
			return false, fmt.Sprintf("%s did not become %s", dep, service.ConditionName(cond))
		}
		return false, ""
	}
	return true, ""
}

// launch starts one attempt.
func (p *proc) launch(now time.Time) {
	if !p.awaitLease() {
		// The context ended while waiting, or the lease outlasted it. Either way
		// this attempt does not happen.
		return
	}

	bin, args := p.eng.cfg.LaunchArgs(p.name)
	logPath := p.eng.logPath(p.name)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		p.setState(StateError, fmt.Sprintf("could not create the log directory: %v", err))
		return
	}

	// Truncate only the first attempt. After that the file is the record of
	// what the previous attempt said on its way out, which is the only account
	// of why it is being restarted.
	first := p.st.Generation == 0
	// A process that asked for it starts each attempt with an empty memory. The
	// file is left alone — the banner above will say a restart happened, and the
	// previous attempt's last words are the reason there is a restart to explain.
	if p.def.TruncateLog {
		p.eng.hub.truncate(p.name)
	}
	spec := LaunchSpec{
		BinPath:  bin,
		Args:     args,
		Env:      p.environ(),
		Dir:      p.workingDir(),
		LogPath:  logPath,
		Truncate: first,
		Banner:   p.banner(now, first),
	}

	run, err := Spawn(spec)
	if err != nil {
		// A launch that did not happen is an exit that did: the policy applies
		// to it exactly as it would to a process that started and died.
		p.scheduleRestart(Exit{Code: -1, Err: err, At: now}, 0, p.st.Restarts)
		return
	}

	p.gen++
	p.run = run
	p.launchAt = now
	p.phaseEnds = now.Add(p.healthBudget())
	if p.readiness != nil {
		p.readiness.restart(now)
	}
	if p.liveness != nil {
		p.liveness.restart(now)
	}

	p.mu.Lock()
	p.st.PID = run.Pid()
	p.st.Generation = p.gen
	p.st.StartedAt = now
	p.st.ReadyAt = time.Time{}
	// The detail describes this attempt. Carrying the last attempt's reason
	// forward would make a process that has just started look like it is still
	// explaining how it died.
	p.st.Detail = ""
	p.mu.Unlock()

	p.startFollower(logPath)
	go p.notifyOnExit(run, p.gen)

	// A process with no readiness signal is ready when it is running. Waiting
	// for a signal it never declared would only ever time out.
	if p.readiness == nil && p.def.ReadyLogLine == "" {
		p.setReady(true)
		p.setState(StateRunning, "")
		return
	}
	p.setState(StateLaunching, "starting")
}

// notifyOnExit waits for the attempt and reports its end, tagged with the
// generation it belongs to.
func (p *proc) notifyOnExit(run Running, gen int64) {
	exit := run.Wait()
	select {
	case p.exits <- exitNotice{gen: gen, exit: exit}:
	case <-p.ctx.Done():
	}
}

func (p *proc) stepLaunching(now time.Time) {
	// A paused process is not being watched: see Engine.Pause. Its readiness
	// deadline is a supervision deadline, and a supervisor that killed a process
	// for not becoming ready while it was stopped would be undoing the pause.
	if p.paused.Load() {
		return
	}
	if now.After(p.phaseEnds) {
		p.setDetail(fmt.Sprintf("did not become ready within %s", p.healthBudget()))
		// Killed rather than left behind: a process that is up but not serving
		// holds its port, so the next start collides with it and `compose ls`
		// reports it as something nobody manages.
		p.takeDown(termRestart, "readiness timed out")
		return
	}

	if p.def.ReadyLogLine != "" && p.eng.hub.contains(p.name, p.def.ReadyLogLine) {
		p.becameReady("its log said it was up")
		return
	}
	if p.readiness == nil {
		return
	}
	if !p.readiness.due(now) {
		return
	}
	p.readiness.advance(now)
	err := service.ProbeSatisfied(p.ctx, p.readiness.probe, p.probeTarget())
	switch p.readiness.observe(err == nil) {
	case verdictHealthy:
		p.becameReady("ready")
	case verdictUnhealthy:
		p.setDetail(fmt.Sprintf("readiness probe failed: %v", err))
		p.takeDown(termRestart, "readiness probe failed")
	}
}

func (p *proc) becameReady(detail string) {
	p.setReady(true)
	p.setState(StateRunning, detail)
}

func (p *proc) stepRunning(now time.Time) {
	// No liveness while paused, for the reason readiness is not watched either:
	// a probe that times out against a process the kernel is not running would
	// restart it, which is the pause undone by the supervisor.
	if p.paused.Load() {
		return
	}
	if p.liveness == nil {
		return
	}
	if !p.liveness.due(now) {
		return
	}
	p.liveness.advance(now)
	err := service.ProbeSatisfied(p.ctx, p.liveness.probe, p.probeTarget())
	if p.liveness.observe(err == nil) != verdictUnhealthy {
		return
	}

	switch p.def.LivenessAction {
	case service.LivenessNotify:
		p.eng.note(p.name, fmt.Sprintf("liveness probe failed: %v", err))
	case service.LivenessStop:
		p.setDetail(fmt.Sprintf("liveness probe failed: %v", err))
		p.mu.Lock()
		p.st.State = StateTerminating
		p.mu.Unlock()
		p.terminating = termStop
		p.beginTerminating()
	default:
		p.setDetail(fmt.Sprintf("liveness probe failed: %v", err))
		p.takeDown(termRestart, "liveness probe failed")
	}
}

func (p *proc) stepRestarting(now time.Time) {
	if now.Before(p.backoffAt) {
		return
	}
	// The guard the whole stop-epoch mechanism exists for: the backoff above is
	// how long a stop has to reach a process that is between incarnations.
	if p.stoppedElsewhere() {
		p.setDetail("stopped while it was waiting to restart")
		p.setState(StateStopped, "stopped")
		return
	}
	p.phaseEnds = now.Add(p.healthBudget())
	p.setState(StatePending, "retrying")
}

func (p *proc) stepTerminating(now time.Time) {
	if p.run != nil && p.run.Alive() {
		if now.After(p.phaseEnds) {
			// The grace is over. SIGKILL cannot be refused.
			_ = p.run.Signal(sigKill())
			p.phaseEnds = now.Add(time.Duration(p.eng.cfg.Timeouts.Kill) * time.Second)
			p.eng.note(p.name, "did not stop in time; killed")
			p.recordForcedStop()
		}
		return
	}
	// The process is gone. For a spawned attempt the exit notice is on its way
	// and will move this on; this is the path for a signal that was not ours to
	// wait for, so the notice never comes.
	if p.run == nil {
		p.finishWithoutExit()
	}
}

func (p *proc) finishWithoutExit() {
	switch p.terminating {
	case termStop:
		p.terminating = termNone
		p.setState(StateStopped, "stopped")
	default:
		p.terminating = termNone
		p.scheduleRestart(Exit{Code: -1, Err: errVanished, At: time.Now()}, 0, p.st.Restarts)
	}
}

// startFollower reads a process's output into the hub.
//
// It reads from the beginning of the file rather than from the end, and the
// difference is the whole of a service's startup: a process prints the address
// it bound in its first milliseconds, and a follower that attached a moment too
// late would show a service that said nothing. The file holds this run's output
// and nothing else — the first launch truncates it — so reading it from zero
// costs one pass over what is at most a few lines.
func (p *proc) startFollower(logPath string) {
	if p.followerStarted {
		return
	}
	p.followerStarted = true
	ctx, cancel := context.WithCancel(p.ctx)
	p.stopFollower = cancel
	w := p.eng.hub.writer(p.name, p.def.DisableAnsiColors)
	go func() {
		defer w.flush()
		_ = service.FollowFileFrom(ctx, logPath, io.SeekStart, w)
	}()
}

// hardStop is the last resort: the engine is going away and nothing will wait
// for a graceful stop.
func (p *proc) hardStop() {
	if p.stopFollower != nil {
		p.stopFollower()
	}
	// Detached means the caller asked to leave this process running, which is
	// the whole of what `--keep` means. Reading the file stops; the process
	// does not.
	if p.detached.Load() {
		return
	}
	if p.run != nil {
		_ = p.run.Signal(sigKill())
		p.recordForcedStop()
	}
}

// recordForcedStop leaves the machine's only trace that a lock this service
// took may still be held.
//
// A killed process cannot release what it holds, so the window has to be waited
// out by whoever starts it next. `compose stop` records that itself; this is the
// path where the *supervisor* did the killing, and without it a start right
// after a `compose up` that had to escalate would not wait.
func (p *proc) recordForcedStop() {
	if p.eng.Store == nil {
		return
	}
	if err := p.eng.Store.MarkForcedStop(p.name); err != nil {
		p.eng.note(p.name, fmt.Sprintf("could not record the forced stop: %v", err))
	}
}

// detach asks the supervisor to leave its process alone when it is cancelled.
func (p *proc) detach() { p.detached.Store(true) }

func (p *proc) setDetail(detail string) {
	p.mu.Lock()
	p.st.Detail = detail
	p.mu.Unlock()
}

// environ is the environment a process is started with.
//
// The stack — the checkout's .env, the catalog's environment, what env_cmds
// computed, then this process's own file and values — is the catalog's to
// describe, and it is asked for it rather than rebuilt here: `compose start` builds
// its environment from the same call, and a service that saw different variables
// depending on which verb started it would make the catalog mean two things.
//
// The injected names go on top, because they describe the run rather than the
// catalog: which of several identical processes this is, which checkout, which
// group.
func (p *proc) environ() []string {
	env := append([]string(nil), os.Environ()...)
	for k, v := range p.eng.cfg.ProcessEnv(p.def) {
		env = append(env, k+"="+v)
	}
	for k, v := range service.RunEnv(p.name, p.eng.namespace, p.def.Group) {
		env = append(env, k+"="+v)
	}
	return env
}

// workingDir is where the process runs. It is the catalog's rule, asked for
// rather than reimplemented: `compose start` and `exec` have to launch in the same
// directory this does, or the same catalog would mean three things.
func (p *proc) workingDir() string { return service.WorkingDir(p.def) }

func (p *proc) probeTarget() service.ProbeTarget {
	port, _ := p.eng.cfg.PortOf(p.name)
	return service.ProbeTarget{
		Port:      port,
		Dir:       p.workingDir(),
		Env:       p.environ(),
		ShellArgs: p.eng.cfg.ShellArgv(),
	}
}

func (p *proc) healthBudget() time.Duration {
	return time.Duration(p.eng.cfg.HealthTimeout(p.name)) * time.Second
}

// banner is the line written into a log being appended to.
//
// A scheduled process gets its own words: its runs are the timer's doing and
// not attempts at staying up, so calling them restarts would describe the one
// thing that is not happening — and numbering them from zero, which is what a
// per-round count does, would say it was the zeroth restart.
func (p *proc) banner(now time.Time, first bool) string {
	if first {
		return ""
	}
	when := now.Format(time.RFC3339)
	if p.sched != nil {
		if !p.st.HasExit {
			return fmt.Sprintf("=== run at %s ===", when)
		}
		return fmt.Sprintf("=== run at %s (%s) ===", when, p.st.Exit)
	}
	if !p.st.HasExit {
		return fmt.Sprintf("=== restart #%d at %s ===", p.st.Restarts, when)
	}
	return fmt.Sprintf("=== restart #%d at %s (%s) ===", p.st.Restarts, when, p.st.Exit)
}

// stoppedElsewhere reports whether the intent recorded in the database says
// this process should be down, or says it for a newer attempt than this one.
//
// # Both halves are needed
//
// The desired state catches a stop that happened while this process was not
// running at all; the epoch catches one that arrived during a restart window,
// where the only trace a stop can leave is a number that moved. A supervisor
// that checked only the first would relaunch past the second, which is exactly
// the bug the epoch exists to prevent.
func (p *proc) stoppedElsewhere() bool {
	if p.eng.Store == nil {
		return false
	}
	rt, err := p.eng.Store.GetServiceRuntime(p.name)
	if err != nil || rt == nil {
		return false
	}
	if rt.DesiredState == store.DesiredStopped {
		return true
	}
	return p.epoch != 0 && rt.StopEpoch != p.epoch
}

// persist writes the observable half of this process's state.
func (p *proc) persist() {
	if p.eng.Store == nil {
		return
	}
	s := p.snapshot()
	rt := &store.ServiceRuntime{
		Name:          p.name,
		State:         string(s.State),
		Ready:         s.Ready,
		RestartCount:  int64(s.Restarts),
		Generation:    s.Generation,
		ExitCode:      s.Exit.Code,
		SupervisorPid: os.Getpid(),
		Groups:        p.def.Group,
	}
	if s.HasExit {
		rt.ExitAt = s.Exit.At.Unix()
	}
	if !s.ReadyAt.IsZero() {
		rt.ReadyAt = s.ReadyAt.Unix()
	}
	_ = p.eng.Store.PutServiceRuntime(rt)
}
