// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
)

// This file is the board's two whole-project actions: restart everything this
// run supervises, and rebuild everything first. They are the two verbs the board
// asks for without naming a process, and under -a they act on every checkout the
// run opened.
//
// Both go through the engines rather than through the one-shot Runtime, and that
// is the point: each engine already owns its checkout's processes — it launched
// them and it is watching them — so a second party stopping and starting them
// would be a stack that two things disagree about. Build is the one piece of the
// one-shot path that can be borrowed, because compiling touches neither the
// processes nor the lease (see build.go).

// The two whole-project verbs, and the shape of a run of one.
const (
	verbRestartAll = "restart-all"
	verbRebuildAll = "rebuild-all"
)

// projectPoll and projectBudget are how often a finished action asks whether
// the stack has stopped moving, and how long it keeps asking.
//
// The budget is well over the backoff cap: a service that has been failing waits
// up to a minute before its next attempt, and reporting a stack that is merely
// waiting its turn as one that never came back would be reporting the wrong
// thing.
const (
	projectPoll   = 250 * time.Millisecond
	projectBudget = 3 * time.Minute
)

// isProjectVerb reports whether a verb acts on the whole run.
func isProjectVerb(verb string) bool {
	return verb == verbRestartAll || verb == verbRebuildAll
}

// projectEngine is what these actions need of one supervisor: what it is
// running, what those are doing, and how to ask for one of them again. It is an
// interface so that the ordering, the skipping and the waiting can be tested
// without supervisors to run them on.
type projectEngine interface {
	Order() []string
	Snapshot() []engine.ProcessState
	Restart(name string) error
}

// checkoutRef is one checkout's share of a whole-project action: the engine that
// owns it, and the name its processes are shown under.
type checkoutRef struct {
	ns  string
	eng projectEngine
}

// projectAction is one run of one of the two verbs.
type projectAction struct {
	verb string
	refs []checkoutRef
	// multi is whether this run spans checkouts, which decides whether the
	// lines it says name one — the same rule the board's rows follow.
	multi bool
	// say publishes a line for the reader. The board shows it in the log pane,
	// where the processes' own lines are: an action somebody asked for is part
	// of what is happening to the project.
	say func(string)
	// build compiles what is about to be restarted. Nil for a plain restart,
	// and the reason the two verbs are one type: everything after the build is
	// the same thing.
	build func(context.Context) error
	// poll and budget default to the constants above, and are fields so that a
	// test can spend neither.
	poll   time.Duration
	budget time.Duration
}

// boardAction is the action a verb asks for, with whatever it needs to carry it
// out — including the build, which only one of the two verbs has.
func boardAction(verb string, r *upRun, say func(string)) projectAction {
	a := projectAction{verb: verb, say: say, multi: r.multi}
	for _, co := range r.checkouts {
		a.refs = append(a.refs, checkoutRef{ns: co.target.Namespace.Name, eng: co.eng})
	}
	if verb == verbRebuildAll {
		a.build = buildAll(r, say)
	}
	return a
}

// run does the build, if this verb has one, and then the restart. What a
// successful build says is its own ("built 13 services in 41s"), so there is
// nothing to add to it: the restart announces itself.
func (a projectAction) run(ctx context.Context) {
	if a.build != nil {
		if err := a.build(ctx); err != nil {
			// Nothing is restarted: the binaries that are up are older than the
			// one somebody has just tried to build, and taking a working stack
			// down to bring it back on the same binaries is not what was asked.
			a.say("编译失败，没有重启服务：" + err.Error())
			return
		}
	}
	a.restartAll(ctx)
}

// restartAll asks every checkout's processes to come back, in dependency order,
// and then watches until the run stops moving.
//
// The checkouts are asked at once and each walks its own order: what a process
// waits for is inside its own checkout, so the order that matters is the one
// each engine keeps (see stepPending, which makes what comes back wait for what
// it depends on), and two independent stacks have no reason to take turns.
func (a projectAction) restartAll(ctx context.Context) {
	out := make([]restartOutcome, len(a.refs))
	var wg sync.WaitGroup
	for i, ref := range a.refs {
		wg.Add(1)
		go func(i int, ref checkoutRef) {
			defer wg.Done()
			out[i] = a.restartOne(ref)
		}(i, ref)
	}
	wg.Wait()

	total, skipped := 0, 0
	parts := make([]string, 0, len(out))
	for _, o := range out {
		total += len(o.asked)
		skipped += o.skipped
		parts = append(parts, fmt.Sprintf("%s %d", o.ns, len(o.asked)))
	}

	line := fmt.Sprintf("重启全部：%d 个服务", total)
	if len(out) > 1 {
		line += "（" + strings.Join(parts, " + ") + "）"
	}
	if skipped > 0 {
		line += fmt.Sprintf("（跳过 %d 个已暂停的）", skipped)
	}
	a.say(line)
	if total == 0 {
		return
	}

	stack, quiet := awaitQuiet(ctx, a.refs, out, a.multi, max(a.poll, projectPoll), a.budgetOrDefault())
	if ctx.Err() != nil {
		// The reader is leaving; whatever the run is doing now is the next
		// run's business, and there is no board left to say it on.
		return
	}
	if !quiet {
		a.say(fmt.Sprintf("等了 %s 还没静下来：%d/%d 就绪，其余仍在动",
			a.budgetOrDefault(), stack.ready, stack.wanted))
		return
	}
	done := fmt.Sprintf("重启完成：%d/%d 就绪", stack.ready, stack.wanted)
	switch {
	case len(stack.broken) > 0:
		done += "，" + strings.Join(stack.broken, "、") + " 没起来"
	case stack.idle > 0:
		// A scheduled or finished process is not a failure to come back, so it
		// is left out of both numbers; saying so once is better than a count
		// that never reaches its own total.
		done += fmt.Sprintf("（另有 %d 个不在运行序列里）", stack.idle)
	}
	a.say(done)
}

// restartOutcome is one checkout's part of the asking: the services it was
// actually told to bring back, and how many were left alone because somebody
// had paused them.
//
// The names rather than a count, because the count is not enough to be honest
// with: a restart that could not be sent — a process the engine no longer owns,
// say — is one this action is not waiting for, and a total that included it
// could report a service as come back that was never asked.
type restartOutcome struct {
	ns      string
	asked   []string
	skipped int
}

// restartOne asks one checkout's services to come back, in the order that
// checkout starts in, and reports what it asked for.
func (a projectAction) restartOne(ref checkoutRef) restartOutcome {
	out := restartOutcome{ns: ref.ns}

	paused := map[string]bool{}
	for _, st := range ref.eng.Snapshot() {
		paused[st.Name] = st.Paused
	}
	for _, name := range ref.eng.Order() {
		if paused[name] {
			// A pause is an instruction, and a restart undoes it on the way —
			// a paused process is continued before it is stopped, or the stop
			// would never be delivered. Doing that to a service somebody
			// deliberately put down would make "restart everything" mean "and
			// forget what I said about one of them".
			out.skipped++
			continue
		}
		if err := ref.eng.Restart(name); err != nil {
			a.say(fmt.Sprintf("%s/%s 重启失败：%v", ref.ns, name, err))
			continue
		}
		out.asked = append(out.asked, name)
	}
	return out
}

func (a projectAction) budgetOrDefault() time.Duration {
	if a.budget > 0 {
		return a.budget
	}
	return projectBudget
}

// stackState is what one reading of the whole run says: how many processes are
// serving, how many are on their way anywhere, how many are not meant to be
// running at all, and which ones did not make it.
type stackState struct {
	ready  int
	moving int
	idle   int
	// wanted is what the ready count is out of: everything asked to restart,
	// less the processes that are not supposed to be serving.
	wanted int
	broken []string
}

// awaitQuiet watches a run until nothing in it is moving, and reports what it
// found. It returns early — quietly, with quiet false — when the budget runs
// out or the reader leaves.
func awaitQuiet(ctx context.Context, refs []checkoutRef, asked []restartOutcome, multi bool, poll, budget time.Duration) (stackState, bool) {
	deadline := time.Now().Add(budget)
	for {
		st := readRun(refs, asked, multi)
		if st.moving == 0 {
			return st, true
		}
		if ctx.Err() != nil || time.Now().After(deadline) {
			return st, false
		}
		select {
		case <-ctx.Done():
			return st, false
		case <-time.After(poll):
		}
	}
}

// readRun counts every checkout's snapshot into one picture of the run.
func readRun(refs []checkoutRef, asked []restartOutcome, multi bool) stackState {
	var st stackState
	for i, ref := range refs {
		one := readStack(ref.eng.Snapshot(), asked[i].asked)
		for j, name := range one.broken {
			// Where the reader will look for it: the board names a process the
			// way this run does, and the summary is read next to it.
			one.broken[j] = qual(multi, ref.ns, name)
		}
		st.ready += one.ready
		st.moving += one.moving
		st.idle += one.idle
		st.wanted += one.wanted
		st.broken = append(st.broken, one.broken...)
	}
	return st
}

// readStack counts one checkout's snapshot. A process is moving while it is in
// one of the four states a restart passes through; anything else has arrived
// somewhere, which is the question this is asked.
//
// What it counts is what the action asked for: a service that was not asked —
// paused by hand, or a restart the engine refused — is not one this action can
// report anything about.
func readStack(states []engine.ProcessState, asked []string) stackState {
	want := make(map[string]bool, len(asked))
	for _, name := range asked {
		want[name] = true
	}
	st := stackState{wanted: len(asked)}
	for _, p := range states {
		if !want[p.Name] {
			continue
		}
		switch p.State {
		case engine.StateRunning:
			if p.Ready {
				st.ready++
			}
		case engine.StatePending, engine.StateLaunching, engine.StateRestarting, engine.StateTerminating:
			st.moving++
		case engine.StateError:
			st.broken = append(st.broken, p.Name)
		case engine.StateScheduled, engine.StateCompleted, engine.StateSkipped, engine.StateStopped:
			st.idle++
		}
	}
	st.wanted -= st.idle
	return st
}

// buildAll compiles what is about to be restarted, one checkout at a time.
//
// One at a time rather than together: a build is a make invocation per checkout,
// and two of them running together would interleave two streams of output into
// one pane and two version stamps into one log for no gain — they contend for
// the same machine either way.
func buildAll(r *upRun, say func(string)) func(context.Context) error {
	return func(ctx context.Context) error {
		for _, co := range r.inOrder(svc.ActionStart) {
			// What this run asked the checkout to supervise, which is what is
			// about to be restarted: the build's targets are the binaries of
			// those services and nothing else.
			if len(co.names) == 0 {
				continue
			}
			if err := buildForBoard(co.eng, co.names, co.target.Namespace.Name, r.multi, say)(ctx); err != nil {
				// The checkout is named: under -a a build failure has to say
				// which stack failed to compile.
				return fmt.Errorf("%s: %w", co.target.Namespace.Name, err)
			}
		}
		return nil
	}
}

// buildForBoard compiles one checkout's services, with the build's own output
// going to the board as it happens.
//
// It is the one-shot Runtime's build rather than a second implementation of it:
// the command, the single invocation that gives the whole selection one version
// stamp, and the failure report are decisions that belong to that package. The
// writers are this side's, because where the output goes is a question about
// who is watching — and during a board run, nothing may be written to the
// terminal except through the board.
func buildForBoard(eng *engine.Engine, names []string, ns string, multi bool, say func(string)) func(context.Context) error {
	return func(ctx context.Context) error {
		// The compiler's own output, live and labelled: its lines interleave
		// with the services' and a reader has to be able to tell them apart.
		// The label is the command's own name rather than the word "make" —
		// the build command is a catalog key, and a stack that builds with
		// something else should not have its output attributed to make. Under
		// -a the checkout is named too, and it is that which tells two
		// checkouts' builds apart.
		label := "build"
		if _, argv := eng.Config().BuildCommand(names); len(argv) > 0 {
			label = filepath.Base(argv[0])
		}
		tag := ""
		if multi {
			tag = ns + ": "
		}
		out := &noteWriter{say: say, prefix: tag}
		raw := &noteWriter{say: say, prefix: tag + label + ": "}
		rt := svc.NewRuntime(svc.Options{
			Config:    eng.Config(),
			Store:     eng.Store,
			Namespace: eng.Namespace(),
			Out:       out,
			ErrOut:    raw,
			BuildOut:  raw,
		})
		results := rt.Build(ctx, names)
		out.Flush()
		raw.Flush()
		for _, res := range results {
			if !res.Failed {
				continue
			}
			if res.Detail == "" {
				res.Detail = "编译没有通过"
			}
			return errors.New(res.Detail)
		}
		return nil
	}
}

// noteWriter turns writes into lines for the board.
//
// A build's output arrives in whatever chunks the compiler chose to write, and
// the log pane takes whole lines; what is left over waits for the rest of it.
// The mutex is for the two writers a build has — its own output and its error
// output — which are different pipes into one reader.
type noteWriter struct {
	say    func(string)
	prefix string

	mu   sync.Mutex
	part string
}

func (w *noteWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.part += string(p)
	for {
		i := strings.IndexByte(w.part, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimSuffix(w.part[:i], "\r")
		w.part = w.part[i+1:]
		w.say(w.prefix + line)
	}
	return len(p), nil
}

// Flush says whatever was written without a newline after it, which is where a
// build's last line goes when the command does not end with one.
func (w *noteWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.part != "" {
		w.say(w.prefix + w.part)
		w.part = ""
	}
}
