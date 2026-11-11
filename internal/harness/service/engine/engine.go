// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package engine supervises a catalog's processes: it starts them in dependency
// order, watches what they declare about themselves, restarts the ones that
// fail, and stops them again.
//
// # What it is not
//
// It is not the CLI. Nothing here knows about cobra, about terminals, or about
// how the output is going to be shown; a caller starts it, reads snapshots and
// events, and stops it. That is what lets the same kernel be driven by
// `compose up`'s TUI, by `compose start`'s one-shot path, and by a test that wants to
// ask what happened without a terminal at all.
//
// It is also not the package that owns the catalog. Its configuration is a
// service.Config it is handed, and its state lives in a store it is handed, so
// a supervisor over one checkout is one value with no globals behind it.
package engine

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/onexstack/onexstack/pkg/ptr"

	"code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// Options is what an engine needs to exist.
type Options struct {
	// Config is the resolved catalog.
	Config *service.Config
	// Store is this checkout's view of the local state. It may be nil, in
	// which case nothing is persisted and nothing is read back — which is what
	// a test that only cares about the state machine wants.
	Store *store.CheckoutStore
	// Lease is where a forced stop is remembered. It is the machine's answer
	// rather than this namespace's — a killed jobserver holds a lock in a
	// backend every checkout shares — so it is the same interface the one-shot
	// path takes, and nil means "do not wait".
	Lease service.Lease
	// Namespace is the checkout's identity: it is what the log directory and
	// the state rows are scoped by.
	Namespace string
	// EventBuffer is how many events a subscriber may fall behind by before it
	// starts losing them. Zero means a default.
	EventBuffer int
	// NoWatch turns off the file watching a catalog may have asked for, for a
	// run that wants the services without the restarts.
	NoWatch bool
	// NoDeps starts the selection without waiting for what it depends on. The
	// dependencies are expected to be running already — started by another
	// supervisor, or by hand — which is what makes it useful for bringing one
	// service up against a running stack rather than bringing the stack up.
	NoDeps bool
	// AllowEnvCmds runs the commands a catalog declares in `env_cmds`. They are
	// off by default because one is code from a file rather than a name of
	// something; see service.RunEnvCmds.
	AllowEnvCmds bool
	// Stderr is where the engine says what it decided but could not act on: an
	// env_cmd that failed, env_cmds that were declared without AllowEnvCmds.
	// nil means nowhere, which is what a test wants.
	Stderr io.Writer
}

// Engine supervises one namespace's selection of processes.
type Engine struct {
	cfg       *service.Config
	Store     *store.CheckoutStore
	lease     service.Lease
	namespace string

	graph *service.Graph
	hub   *logHub
	bus   *bus

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu    sync.Mutex
	procs map[string]*proc
	order []string
	// startedAt is when supervision began, for the one endpoint that reports how
	// long this has been going.
	startedAt time.Time

	// shutdownOnce makes the cascade happen once, whichever process asked for
	// it first: a project that is coming down should not be asked to come down
	// four more times.
	shutdownOnce sync.Once
	// stopped records that a stop is already in progress, so a second one waits
	// for the first rather than racing it.
	stopped bool
	// noWatch is the caller having asked for the services without the file
	// watching their catalog may have declared.
	noWatch bool
	// allowEnvCmds and stderr drive the one thing the engine runs on the
	// catalog's behalf rather than on a process's: the project's env_cmds.
	allowEnvCmds bool
	stderr       io.Writer
	// noDeps is --no-deps: the selection ignores the edges its processes
	// declared. See stepPending, which is the one place that reads it.
	noDeps bool
}

// New builds an engine over a catalog. It starts nothing.
func New(o Options) (*Engine, error) {
	if o.Config == nil {
		return nil, fmt.Errorf("engine: no catalog")
	}
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		cfg:       o.Config,
		Store:     o.Store,
		lease:     o.Lease,
		namespace: o.Namespace,
		procs:     map[string]*proc{},
		ctx:       ctx,
		cancel:    cancel,
		noWatch:   o.NoWatch,
		stderr:    o.Stderr,

		allowEnvCmds: o.AllowEnvCmds,
		noDeps:       o.NoDeps,
	}
	e.bus = newBus()
	e.hub = newLogHub(o.Config.LogLength, e.bus.publish)
	return e, nil
}

// Namespace is the checkout this engine is scoped to.
func (e *Engine) Namespace() string { return e.namespace }

// Config is the catalog it was built over.
func (e *Engine) Config() *service.Config { return e.cfg }

// StartedAt is when supervision began, or the zero time before it does. It is
// the moment the first process was launched rather than the moment the engine
// was built, because "how long has this been up" is a question about the run.
func (e *Engine) StartedAt() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.startedAt
}

// Graph is the dependency graph of what is being supervised, or nil before a
// start. It is what answers "what depends on what", which is the one thing about
// a project that no list of processes can show.
func (e *Engine) Graph() *service.Graph {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.graph
}

// Start begins supervising the selection and returns once every process has
// settled — that is, once none of them is still waiting to be launched.
//
// # Why it returns before the project is "up"
//
// A process that is restarting forever is settled: the supervisor has done its
// part and will keep doing it. Waiting for such a process to become healthy
// would mean `compose up` never returning on a service that is broken, which is
// precisely the state a person is trying to look at.
func (e *Engine) Start(ctx context.Context, sel []string) error {
	if len(sel) == 0 {
		return nil
	}
	graph, err := e.cfg.BuildGraph(sel)
	if err != nil {
		return err
	}

	e.mu.Lock()
	if len(e.procs) > 0 {
		e.mu.Unlock()
		return fmt.Errorf("engine: already started")
	}
	e.graph = graph
	e.order = graph.TopoOrder()
	e.startedAt = time.Now()
	for _, name := range sel {
		e.procs[name] = nil // reserved before the goroutine can be seen
	}
	procs := make([]*proc, 0, len(sel))
	for _, name := range sel {
		p := newProc(e, name)
		procs = append(procs, p)
		e.procs[name] = p
	}
	e.mu.Unlock()

	e.runEnvCmds(ctx)

	// Intent first: a supervisor that starts working before it has said what it
	// wants would be reading the intent of whatever ran last.
	for _, name := range sel {
		if e.Store != nil {
			_ = e.Store.MarkDesired(name, store.DesiredRunning)
		}
	}
	for _, p := range procs {
		e.attemptFrom(p)
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			p.loop()
		}()
	}
	if !e.noWatch {
		for _, p := range procs {
			e.watchProcess(p)
		}
	}

	return e.awaitSettled(ctx, procs)
}

// runEnvCmds gives the project's `env_cmds` their one run, before anything is
// launched, and records what they printed on the catalog so every process sees
// it.
//
// It reports rather than fails. A variable that could not be computed leaves a
// service that starts without it — which a person can see and do something
// about — while refusing to start at all leaves a supervisor with nothing to
// supervise and the same missing variable.
func (e *Engine) runEnvCmds(ctx context.Context) {
	if len(e.cfg.EnvCmds) == 0 {
		return
	}
	if !e.allowEnvCmds {
		e.warnf("%d env_cmds were declared and not run; pass --allow-env-cmds to run them",
			len(e.cfg.EnvCmds))
		return
	}
	values, errs := e.cfg.RunEnvCmds(ctx)
	e.cfg.SetEnvCmdValues(values)
	for _, err := range errs {
		e.warnf("env_cmd did not run: %v", err)
	}
}

// warnf is where the engine says something it decided not to do. It exists
// because the two ways to run this — a board on a terminal and a line per change
// — both need to hear about it, and neither is the engine's business.
func (e *Engine) warnf(format string, args ...any) {
	if e.stderr == nil {
		return
	}
	fmt.Fprintf(e.stderr, "harness compose: "+format+"\n", args...)
}

// watchProcess starts looking at the files a process watches.
func (e *Engine) watchProcess(p *proc) {
	w, err := newWatcher(p.def.Watch, e.cfg.RepoRoot(), e.logPath(p.name))
	if err != nil {
		// Said rather than swallowed: a watch pattern that is not a pattern is a
		// configuration mistake, and the alternative is a file that never
		// triggers anything and no clue why.
		e.note(p.name, err.Error())
		return
	}
	if w == nil {
		return
	}
	// A watcher that only reports is a real choice — a config directory worth
	// noticing is not always a process worth restarting — and so is one that
	// restarts only the process whose files changed.
	restart := ptr.FromOr(p.def.Watch.Restart, true)
	cascade := ptr.FromOr(p.def.Watch.Cascade, true)

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		flap := newFlapDetector()
		t := time.NewTicker(watchTick)
		defer t.Stop()
		for {
			select {
			case <-e.ctx.Done():
				return
			case <-t.C:
				file, ok := w.changed(time.Now())
				if !ok {
					continue
				}
				// A paused process is not being supervised, and that includes
				// this: somebody who stopped a process on purpose has not asked
				// for a file to start it again. See Engine.Pause.
				if p.paused.Load() {
					continue
				}
				if !restart {
					e.note(p.name, file+" changed")
					continue
				}
				if flap.record(p.name, time.Now()) {
					// Taken away rather than throttled: a process in this state
					// is restarting itself, and every further restart makes it
					// worse. Saying why is the whole of what is left to do, and
					// the message names the two ways out.
					flap.forget(p.name)
					e.note(p.name, fmt.Sprintf(
						"restarted %d times in %s, the last time because %s changed — watching this "+
							"process is off until the supervisor is restarted; exclude what it "+
							"writes, or narrow watch",
						flapThreshold, flapWindow, file))
					return
				}
				e.watchFired(p.name, file, cascade)
			}
		}
	}()
}

// watchFired restarts a process, and with it everything built on it when the
// catalog asked for a cascade.
//
// The cascade is what makes a watched file useful: a service restarted on its
// own while a dependent keeps talking to the old one is a run that is
// inconsistent until somebody notices. Dependents come back in dependency
// order, so each is restarted after the thing it depends on.
func (e *Engine) watchFired(name, file string, cascade bool) {
	targets := []string{name}
	if cascade {
		targets = append(targets, e.dependentsOf(name)...)
	}
	for _, target := range targets {
		_ = e.command(target, command{
			kind:      cmdRestart,
			reason:    "watch: " + file + " changed",
			automatic: true,
		})
	}
}

// dependentsOf is everything that transitively depends on a process, in
// dependency order.
func (e *Engine) dependentsOf(name string) []string {
	e.mu.Lock()
	g := e.graph
	e.mu.Unlock()
	if g == nil {
		return nil
	}
	return g.Dependents(name)
}

// attemptFrom records the stop epoch this attempt is being made under. Every
// later decision to (re)launch is checked against it.
func (e *Engine) attemptFrom(p *proc) {
	if e.Store == nil {
		return
	}
	if rt, err := e.Store.GetServiceRuntime(p.name); err == nil && rt != nil {
		p.epoch = rt.StopEpoch
	}
}

// awaitSettled waits until no process is waiting to be launched, or ctx ends.
func (e *Engine) awaitSettled(ctx context.Context, procs []*proc) error {
	var pending sync.WaitGroup
	for _, p := range procs {
		pending.Add(1)
		go func() {
			defer pending.Done()
			select {
			case <-p.settled:
			case <-ctx.Done():
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		pending.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Stop takes every process down, in reverse dependency order.
//
// # What "ordered" buys, and why it is the default
//
// In reverse dependency order, one at a time, each waited for before the next
// is asked: a dependent should be gone before the thing it depends on starts
// going, or its last act is a request to something that is already leaving.
// `ordered_shutdown: false` sends every stop at once and waits for them
// together, which is what a project of unrelated services wants — a checkout of
// independent apiservers has no reason to stop ten times, one after another.
//
// Waiting for "gone" rather than for "the command was taken" is the whole of
// the difference: taking a stop is instantaneous — the supervisor signals and
// replies — so waiting for that would make the two settings behave alike.
func (e *Engine) Stop(ctx context.Context) error {
	e.mu.Lock()
	already := e.stopped
	e.stopped = true
	procs := e.sortedProcs()
	e.mu.Unlock()

	if already {
		return e.waitGone(ctx, procs)
	}

	if !e.cfg.ShutdownInOrder() {
		for _, p := range procs {
			if err := e.sendStop(ctx, p); err != nil {
				return err
			}
		}
		return e.waitGone(ctx, procs)
	}
	for _, p := range procs {
		if err := e.sendStop(ctx, p); err != nil {
			return err
		}
		if err := e.waitGone(ctx, []*proc{p}); err != nil {
			return err
		}
	}
	return nil
}

// sendStop hands one process its stop, and waits only for it to be taken.
func (e *Engine) sendStop(ctx context.Context, p *proc) error {
	reply := make(chan error, 1)
	select {
	case p.cmds <- command{kind: cmdStop, reply: reply}:
	case <-p.ctx.Done():
		return nil // already retired; nothing left to ask
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-reply:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// sortedProcs returns the processes in reverse topological order.
func (e *Engine) sortedProcs() []*proc {
	out := make([]*proc, 0, len(e.order))
	for i := len(e.order) - 1; i >= 0; i-- {
		if p := e.procs[e.order[i]]; p != nil {
			out = append(out, p)
		}
	}
	return out
}

// waitGone waits for every process to have arrived somewhere it can stay, and
// only then lets go of the supervisors.
//
// Waiting on the goroutines directly would hang: a supervisor that has finished
// stopping a process is idle, not gone, and it goes on being idle until the
// engine is closed. What a stop is waiting for is the processes, so that is
// what it watches.
func (e *Engine) waitGone(ctx context.Context, procs []*proc) error {
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		settled := true
		for _, p := range procs {
			if !p.snapshot().State.Terminal() {
				settled = false
				break
			}
		}
		if settled {
			for _, p := range procs {
				p.cancel()
			}
			return nil
		}
		select {
		case <-t.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Close releases everything the engine holds. It is safe to call after Stop,
// and it is the only thing that stops a supervisor that was never stopped.
func (e *Engine) Close() {
	e.cancel()
	e.wg.Wait()
}

// Detach stops supervising without touching what is being supervised.
//
// # What it is for
//
// `up --keep` starts services and then leaves. Closing the engine would take
// them down on the way out — a supervisor that has been cancelled kills what it
// was watching, because the alternative is a supervisor that leaves processes
// it can no longer account for — so leaving them needs to be said out loud.
//
// What is left behind is exactly what `compose start` leaves behind: processes in
// their own sessions with nobody watching, which the next command finds through
// the state rows.
func (e *Engine) Detach() {
	e.mu.Lock()
	procs := make([]*proc, 0, len(e.procs))
	for _, p := range e.procs {
		if p != nil {
			procs = append(procs, p)
		}
	}
	e.mu.Unlock()

	for _, p := range procs {
		p.detach()
	}
	e.Close()
}

// Restart takes one process down and brings it back.
//
// It exists for the reader who is watching a board: a service that is wedged is
// the ordinary reason somebody is looking at one, and the alternative to asking
// for a restart from here is opening a second terminal to ask from there.
//
// The request goes through the process's own supervisor rather than around it,
// so it cannot race a restart that was already in flight: what a restart means
// is decided in one place, by the goroutine that owns the state.
func (e *Engine) Restart(name string) error {
	return e.command(name, command{kind: cmdRestart, reason: "restarted by hand"})
}

// StopOne takes one process down and leaves it down.
func (e *Engine) StopOne(name string) error {
	return e.command(name, command{kind: cmdStop, reason: "stopped by hand"})
}

// Note publishes a line about something this engine is being asked to do that
// is not one process's state change.
//
// It exists for the caller's own actions — restarting the whole selection,
// rebuilding it first — which are things a reader asked for and therefore things
// a reader should watch happen. What the processes say reaches a front end
// through this same stream, and an action that reported itself anywhere else
// would be the one thing on the screen that is not on it.
//
// name is the process the line is about, or "" for the project.
func (e *Engine) Note(name, message string) {
	e.note(name, message)
}

// command sends one and says so on the event stream when it cannot be taken.
//
// The note is why this is not just send: a reader asked for something from a
// board, and an answer that only reaches the code that drew the board is an
// answer nobody sees.
func (e *Engine) command(name string, c command) error {
	if err := e.send(name, c); err != nil {
		e.note(name, err.Error())
		return err
	}
	return nil
}

// send hands a command to a process's supervisor and waits for it to be taken.
func (e *Engine) send(name string, c command) error {
	e.mu.Lock()
	p := e.procs[name]
	e.mu.Unlock()
	if p == nil {
		return fmt.Errorf("engine: %s is not supervised here", name)
	}

	reply := make(chan error, 1)
	c.reply = reply
	select {
	case p.cmds <- c:
	case <-p.ctx.Done():
		// The supervisor has gone. Nothing was asked of it, and pretending
		// otherwise would report a restart that did not happen.
		return fmt.Errorf("engine: %s is no longer supervised", name)
	}
	select {
	case err := <-reply:
		return err
	case <-p.ctx.Done():
		return nil
	}
}

// requestShutdown asks the whole project to come down, because one of its
// processes said so.
func (e *Engine) requestShutdown(reason string) {
	e.shutdownOnce.Do(func() {
		e.bus.publish(Event{Kind: EventNote, Detail: "shutting down: " + reason})
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			_ = e.Stop(ctx)
		}()
	})
}

// note publishes something worth saying that is not a state change.
func (e *Engine) note(name, message string) {
	e.bus.publish(Event{Kind: EventNote, Process: name, Detail: message})
}

// markRunning records that a service is wanted up.
func (e *Engine) markRunning(name string) {
	if e.Store == nil {
		return
	}
	_ = e.Store.MarkDesired(name, store.DesiredRunning)
}

// epochOf is the stop epoch a service is currently at, or zero when nothing
// records one.
func (e *Engine) epochOf(name string) int64 {
	if e.Store == nil {
		return 0
	}
	rt, err := e.Store.GetServiceRuntime(name)
	if err != nil || rt == nil {
		return 0
	}
	return rt.StopEpoch
}

// has reports whether a name is part of this engine's selection.
func (e *Engine) has(name string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, ok := e.procs[name]
	return ok
}

// targetOf is the snapshot a waiter on a dependency sees.
func (e *Engine) targetOf(name string) Target {
	e.mu.Lock()
	p := e.procs[name]
	e.mu.Unlock()
	if p == nil {
		// Outside the selection. BuildGraph does not record such an edge, so
		// reaching here means the graph and the process table disagree; saying
		// "started" lets the dependent proceed rather than wait forever on
		// something nobody is going to start.
		return Target{Name: name, State: StateRunning, Ready: true}
	}
	s := p.snapshot()
	t := Target{Name: name, State: s.State, Ready: s.Ready}
	if p.def.ReadyLogLine != "" {
		t.LogSeen = e.hub.contains(name, p.def.ReadyLogLine)
	}
	return t
}

// logPath is where a process's output goes.
func (e *Engine) logPath(name string) string {
	return e.cfg.LogPath(e.namespace, name)
}

// ProcessState is what a reader can see of one process.
type ProcessState struct {
	Name     string
	Groups   []string
	State    State
	Ready    bool
	Restarts int
	PID      int
	Detail   string
	// Paused says the process is stopped by request. It is a flag rather than a
	// state because it is not a place in the machine's life: a paused process is
	// Running and stays Running — it exists, it holds what it holds, it is simply
	// not being scheduled. See Engine.Pause.
	Paused bool
	// Since is when the current state began, which is what makes "restarting"
	// answerable as "for how long".
	Since     time.Time
	StartedAt time.Time
	ReadyAt   time.Time
	Exit      Exit
	HasExit   bool
}

// Snapshot returns every process's state, in dependency order.
func (e *Engine) Snapshot() []ProcessState {
	e.mu.Lock()
	order := append([]string(nil), e.order...)
	e.mu.Unlock()

	out := make([]ProcessState, 0, len(order))
	for _, name := range order {
		e.mu.Lock()
		p := e.procs[name]
		e.mu.Unlock()
		if p == nil {
			continue
		}
		s := p.snapshot()
		out = append(out, ProcessState{
			Name:      name,
			Groups:    append([]string(nil), p.def.Group...),
			State:     s.State,
			Ready:     s.Ready,
			Restarts:  s.Restarts,
			PID:       s.PID,
			Detail:    s.Detail,
			Paused:    p.paused.Load(),
			Since:     s.Since,
			StartedAt: s.StartedAt,
			ReadyAt:   s.ReadyAt,
			Exit:      s.Exit,
			HasExit:   s.HasExit,
		})
	}
	return out
}

// Lines returns a process's recent output.
func (e *Engine) Lines(name string, tail int) []string { return e.hub.lines(name, tail) }

// SilentFor is how long a process has been saying nothing, and whether it has
// ever said anything. The second half matters: a process that has been up for an
// hour without a line and one that started a second ago are different answers to
// "is this working", and the same number would be showing neither.
func (e *Engine) SilentFor(name string) (time.Duration, bool) {
	return e.hub.silentFor(name, time.Now())
}

// Signal sends a named signal to a process and everything it started.
//
// The name is parsed strictly, unlike a catalog's `shutdown.signal`: a catalog
// that misspells one gets the default and is read by somebody who wrote it,
// while this arrives over a wire from a caller that is not here to be asked.
// SIGKILL is allowed, and deliberately: refusing it would not stop anybody, it
// would only make the supervisor's own last resort look like a privilege.
func (e *Engine) Signal(name, signal string) error {
	p, ok := e.proc(name)
	if !ok {
		return fmt.Errorf("engine: no process %q", name)
	}
	sig, err := NamedSignal(signal)
	if err != nil {
		return err
	}
	p.mu.Lock()
	run := p.run
	p.mu.Unlock()
	if run == nil {
		return fmt.Errorf("engine: %s is not running", name)
	}
	if err := run.Signal(sig); err != nil {
		return fmt.Errorf("engine: signal %s: %w", name, err)
	}
	e.note(name, "sent "+signal)
	return nil
}

// Pause stops a process from being scheduled, keeping it in memory: everything
// it holds — its port, its open files, its half-finished request — stays.
//
// It is SIGSTOP and not a stop, and the difference is the whole point: a stopped
// service is gone and has to come back up, while a paused one resumes where it
// was. What a pause is useful for is the awkward minute in the middle of
// something — putting a service aside rather than taking it down.
//
// # What pausing suspends
//
// Supervising it. A liveness probe against a process the kernel is not running
// would fail, and a supervisor that restarted it on that basis would undo the
// pause immediately; the same is true of readiness. So while a process is
// paused, its probes are not evaluated and its files are not looked at — the
// operator has said what should happen to it, and it is not this.
//
// A stop or a restart still works, and unpauses on the way: SIGTERM to a stopped
// process is not delivered until it is continued, so the stop would otherwise
// sit out its whole grace period and end in SIGKILL.
func (e *Engine) Pause(name string) error {
	p, ok := e.proc(name)
	if !ok {
		return fmt.Errorf("engine: no process %q", name)
	}
	p.mu.Lock()
	run := p.run
	p.mu.Unlock()
	if run == nil {
		return fmt.Errorf("engine: %s is not running", name)
	}
	if p.paused.Swap(true) {
		return nil // already paused, and saying so twice is not a second pause
	}
	if err := run.Signal(sigStop()); err != nil {
		p.paused.Store(false)
		return fmt.Errorf("engine: pause %s: %w", name, err)
	}
	e.note(name, "paused: the process is stopped, its port and files are held")
	return nil
}

// Unpause lets a paused process run again.
func (e *Engine) Unpause(name string) error {
	p, ok := e.proc(name)
	if !ok {
		return fmt.Errorf("engine: no process %q", name)
	}
	if !p.paused.Swap(false) {
		return nil
	}
	p.mu.Lock()
	run := p.run
	p.mu.Unlock()
	if run == nil {
		return nil
	}
	if err := run.Signal(sigCont()); err != nil {
		return fmt.Errorf("engine: unpause %s: %w", name, err)
	}
	e.note(name, "unpaused")
	return nil
}

// TruncateLog throws away what the engine remembers of a process's output.
//
// The file on disk is not touched: it is the record, and it is the one thing a
// person can still read after the engine is gone. This forgets the cache of it,
// which is what a reader who has been staring at a scrolling pane wants — a
// clean screen, without losing the history underneath.
func (e *Engine) TruncateLog(name string) bool {
	if _, ok := e.proc(name); !ok {
		return false
	}
	e.hub.truncate(name)
	return true
}

// proc finds a supervised process by name.
func (e *Engine) proc(name string) (*proc, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.procs[name]
	return p, ok && p != nil
}

// Subscribe returns a reader for the engine's events.
func (e *Engine) Subscribe(buf int) *Subscription { return e.bus.subscribe(buf) }

// Order is the dependency order the engine works in.
func (e *Engine) Order() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.order...)
}

// Describe renders one process's state the way a line of output would.
func Describe(s ProcessState) string {
	var b strings.Builder
	b.WriteString(string(s.State))
	if s.Ready {
		b.WriteString(" ready")
	}
	if s.PID != 0 {
		fmt.Fprintf(&b, " pid %d", s.PID)
	}
	if s.Restarts > 0 {
		fmt.Fprintf(&b, " restarts %d", s.Restarts)
	}
	if s.Detail != "" {
		b.WriteString(" — ")
		b.WriteString(s.Detail)
	}
	return b.String()
}
