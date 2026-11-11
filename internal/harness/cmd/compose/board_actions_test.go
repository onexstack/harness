// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
)

// scriptedSupervisor is a supervisor that answers from what a test wrote down:
// what it is running, what those are doing, and where a restart puts them.
//
// A restart is what makes a stack move, so the first one is also what changes
// the answers — which is the race the wait is there for: the moment the loop has
// asked for everything, the snapshot still says what it said a moment ago.
type scriptedSupervisor struct {
	order  []string
	states []engine.ProcessState
	// after replaces states from the first restart on. Nil means the stack never
	// moves, which is what a test of the timeout wants.
	after []engine.ProcessState
	// fail names the processes a restart is refused for.
	fail map[string]error
	// restarts is every name a restart was accepted for, in order.
	restarts []string
	// snapshots counts the reads, so that a test can say the wait stopped
	// asking once the answer was quiet.
	snapshots int
}

func (f *scriptedSupervisor) Order() []string { return f.order }

func (f *scriptedSupervisor) Snapshot() []engine.ProcessState {
	f.snapshots++
	return f.states
}

func (f *scriptedSupervisor) Restart(name string) error {
	if err := f.fail[name]; err != nil {
		return err
	}
	f.restarts = append(f.restarts, name)
	if f.after != nil {
		f.states, f.after = f.after, nil
	}
	return nil
}

// running is one process that is up and serving.
func running(name string) engine.ProcessState {
	return engine.ProcessState{Name: name, State: engine.StateRunning, Ready: true}
}

// actionOver runs an action for a test and collects what it said.
func actionOver(a projectAction, sup projectEngine) []string {
	a.refs = []checkoutRef{{ns: "onex", eng: sup}}
	var said []string
	a.say = func(line string) { said = append(said, line) }
	a.poll = time.Millisecond
	a.budget = time.Second
	a.run(context.Background())
	return said
}

// TestRestartAllAsksForEveryServiceOnceInOrder: the order is the one the stack
// starts in, so that what nothing depends on is coming back while the rest are
// still going down — the waits in between are the engine's, and asking in the
// right order is what lets them resolve.
func TestRestartAllAsksForEveryServiceOnceInOrder(t *testing.T) {
	sup := &scriptedSupervisor{
		order: []string{"db", "api", "web"},
		states: []engine.ProcessState{
			running("db"), running("api"), running("web"),
		},
		after: []engine.ProcessState{running("db"), running("api"), running("web")},
	}

	said := actionOver(projectAction{verb: verbRestartAll}, sup)

	if got, want := strings.Join(sup.restarts, " "), "db api web"; got != want {
		t.Errorf("restarted %q, want %q", got, want)
	}
	if got := said[len(said)-1]; got != "重启完成：3/3 就绪" {
		t.Errorf("the run ended with %q", got)
	}
	if !strings.Contains(strings.Join(said, "\n"), "重启全部：3 个服务") {
		t.Errorf("the run did not say what it was doing: %v", said)
	}
}

// TestRestartAllLeavesAPausedServiceAlone: a pause is an instruction, and a
// restart undoes it on the way — a paused process is continued before it can be
// stopped at all. Doing that to a service somebody deliberately put down would
// make "restart everything" mean "and forget what I said about one of them".
func TestRestartAllLeavesAPausedServiceAlone(t *testing.T) {
	paused := running("api")
	paused.Paused = true
	sup := &scriptedSupervisor{
		order:  []string{"db", "api", "web"},
		states: []engine.ProcessState{running("db"), paused, running("web")},
		after:  []engine.ProcessState{running("db"), paused, running("web")},
	}

	said := actionOver(projectAction{verb: verbRestartAll}, sup)

	if got, want := strings.Join(sup.restarts, " "), "db web"; got != want {
		t.Errorf("restarted %q, want %q", got, want)
	}
	// Said out loud rather than left for the reader to notice: a service that
	// did not come back and a service that was not asked to look the same. It
	// is also not in the count, which is why the count is out of two.
	something := strings.Join(said, "\n")
	if !strings.Contains(something, "跳过 1 个已暂停的") {
		t.Errorf("the run does not mention the pause: %v", said)
	}
	if got := said[len(said)-1]; got != "重启完成：2/2 就绪" {
		t.Errorf("the run ended with %q", got)
	}
}

// TestRestartAllDoesNotCountWhatIsNotSupposedToBeServing: a scheduled job
// between runs, or a one-shot that has finished, is not a service that failed to
// come back — counting them among the expected would leave the total a reader
// can never see reached.
func TestRestartAllDoesNotCountWhatIsNotSupposedToBeServing(t *testing.T) {
	sup := &scriptedSupervisor{
		order: []string{"cron", "db"},
		states: []engine.ProcessState{
			{Name: "cron", State: engine.StateScheduled, Detail: "next run in 4m"},
			running("db"),
		},
		after: []engine.ProcessState{
			{Name: "cron", State: engine.StateScheduled, Detail: "next run in 4m"},
			running("db"),
		},
	}

	said := actionOver(projectAction{verb: verbRestartAll}, sup)

	if got := said[len(said)-1]; got != "重启完成：1/1 就绪（另有 1 个不在运行序列里）" {
		t.Errorf("the run ended with %q", got)
	}
}

// TestRestartAllNamesWhatDidNotComeBack: the count on its own sends a reader
// looking through the list for which one it was, and a name is one word.
func TestRestartAllNamesWhatDidNotComeBack(t *testing.T) {
	sup := &scriptedSupervisor{
		order: []string{"db", "chat"},
		states: []engine.ProcessState{
			running("db"), running("chat"),
		},
		after: []engine.ProcessState{
			running("db"),
			{Name: "chat", State: engine.StateError, Detail: "ready; restart is off"},
		},
	}

	said := actionOver(projectAction{verb: verbRestartAll}, sup)

	if got := said[len(said)-1]; got != "重启完成：1/2 就绪，chat 没起来" {
		t.Errorf("the run ended with %q", got)
	}
}

// TestRestartAllGivesUpWaitingRatherThanWaitingForever: a service that keeps
// failing is not a reason to stop the board from saying anything; the reader
// asked for a restart and is owed an answer about it.
func TestRestartAllGivesUpWaitingRatherThanWaitingForever(t *testing.T) {
	sup := &scriptedSupervisor{
		order:  []string{"db"},
		states: []engine.ProcessState{running("db")},
		after:  []engine.ProcessState{{Name: "db", State: engine.StateRestarting, Detail: "retrying"}},
	}
	a := projectAction{verb: verbRestartAll, refs: []checkoutRef{{ns: "onex", eng: sup}}}
	a.poll, a.budget = time.Millisecond, 5*time.Millisecond
	var said []string
	a.say = func(line string) { said = append(said, line) }
	a.run(context.Background())

	last := said[len(said)-1]
	if !strings.Contains(last, "还没静下来") || !strings.Contains(last, "0/1 就绪") {
		t.Errorf("the run ended with %q, want a timeout with the count", last)
	}
}

// TestAFailedBuildStopsBeforeAnythingIsRestarted: the point of the verb is that
// the running stack is replaced by a newer one, and a build that failed has not
// produced one — taking a working stack down to bring it back on the same
// binaries is not what was asked for.
func TestAFailedBuildStopsBeforeAnythingIsRestarted(t *testing.T) {
	sup := &scriptedSupervisor{order: []string{"db"}, states: []engine.ProcessState{running("db")}}

	said := actionOver(projectAction{
		verb:  verbRebuildAll,
		build: func(context.Context) error { return errors.New("exit status 2") },
	}, sup)

	if len(sup.restarts) != 0 {
		t.Errorf("a failed build still restarted %v", sup.restarts)
	}
	if got := said[len(said)-1]; !strings.Contains(got, "编译失败，没有重启服务") || !strings.Contains(got, "exit status 2") {
		t.Errorf("the run ended with %q", got)
	}
}

// TestABuildIsFollowedByTheRestart: the two halves are one verb — a build that
// worked is a build whose result is about to be what is running.
func TestABuildIsFollowedByTheRestart(t *testing.T) {
	sup := &scriptedSupervisor{
		order:  []string{"db"},
		states: []engine.ProcessState{running("db")},
		after:  []engine.ProcessState{running("db")},
	}
	built := false

	said := actionOver(projectAction{
		verb: verbRebuildAll,
		build: func(context.Context) error {
			built = true
			return nil
		},
	}, sup)

	if !built || len(sup.restarts) != 1 {
		t.Fatalf("built=%v restarts=%v", built, sup.restarts)
	}
	if got := said[len(said)-1]; got != "重启完成：1/1 就绪" {
		t.Errorf("the run ended with %q", got)
	}
}

// TestNoteWriterSplitsWhatTheCompilerWrote: the compiler writes in whatever
// chunks it chose, and the log pane takes whole lines. A line that has not ended
// yet is not a line, and the last one of all may never end.
func TestNoteWriterSplitsWhatTheCompilerWrote(t *testing.T) {
	var got []string
	w := &noteWriter{say: func(line string) { got = append(got, line) }, prefix: "make: "}
	if _, err := w.Write([]byte("go build -o a\nbuilding b")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(" and c\r\n")); err != nil {
		t.Fatal(err)
	}
	w.Flush()

	want := []string{"make: go build -o a", "make: building b and c"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the writer produced %q, want %q", got, want)
	}
}

// TestBuildingForTheBoardSaysWhatTheCommandSaid is the half of this that cannot
// be reasoned about from the outside: that the one-shot Runtime takes the
// options the board hands it, and that a build's output comes out as lines for
// the log pane rather than as bytes written to a terminal the board is drawing
// on — which is the one thing that must never happen during a board run.
func TestBuildingForTheBoardSaysWhatTheCommandSaid(t *testing.T) {
	cfg := loadCatalog(t, `version: 2
build:
  command: "/bin/echo compiling"
processes:
  agent:
    port: none
  chat:
    port: none
`)
	eng, err := engine.New(engine.Options{Config: cfg, Namespace: "test"})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	defer eng.Close()

	var said []string
	build := buildForBoard(eng, []string{"agent", "chat"}, "onex", false, func(line string) { said = append(said, line) })
	if err := build(context.Background()); err != nil {
		t.Fatalf("build: %v", err)
	}

	joined := strings.Join(said, "\n")
	// The Runtime's own account of what it is doing...
	if !strings.Contains(joined, "building 2 services") {
		t.Errorf("the build did not say what it was building:\n%s", joined)
	}
	// ...and the command's output, labelled with the command rather than with
	// make, because the build command is a catalog key.
	if !strings.Contains(joined, "echo: compiling") {
		t.Errorf("the compiler's own line is not on the board:\n%s", joined)
	}
}

// TestABuildThatFailsIsAnError: the board turns this into "编译失败，没有重启服务"
// ("build failed, no services restarted") and the reason is the command's own.
func TestABuildThatFailsIsAnError(t *testing.T) {
	// `sh -c exit1` is a command that does not exist, which is a build that
	// failed — the same shape a compiler error has, and one that needs neither
	// a compiler nor a shell of its own to produce.
	cfg := loadCatalog(t, `version: 2
build:
  command: "/bin/sh -c exit1"
processes:
  agent:
    port: none
`)
	eng, err := engine.New(engine.Options{Config: cfg, Namespace: "test"})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	defer eng.Close()

	err = buildForBoard(eng, []string{"agent"}, "onex", false, func(string) {})(context.Background())
	if err == nil {
		t.Fatal("a build that exited non-zero was reported as one that worked")
	}
	if !strings.Contains(err.Error(), "exit status") {
		t.Errorf("the error is %q, want the command's own", err)
	}
}

// TestAPausedServiceIsStillOnTheBoard: the skip is about the action, not about
// the process — it is still supervised, still shown, and still one keystroke
// from being brought back on its own.
func TestAPausedServiceIsStillOnTheBoard(t *testing.T) {
	paused := running("api")
	paused.Paused = true
	sup := &scriptedSupervisor{
		order:  []string{"api"},
		states: []engine.ProcessState{paused},
	}
	said := actionOver(projectAction{verb: verbRestartAll}, sup)

	if len(sup.restarts) != 0 {
		t.Errorf("restarted %v", sup.restarts)
	}
	if got := fmt.Sprint(said); !strings.Contains(got, "跳过 1 个已暂停的") {
		t.Errorf("said %s", got)
	}
}

// TestRestartAllAsksEveryCheckoutItSupervises: under -a the verb is one
// keystroke for the whole machine, and the line it says has to add up — with
// the split, because "3 个服务" ("3 services") over two stacks is a number a reader cannot
// check against anything on the screen.
func TestRestartAllAsksEveryCheckoutItSupervises(t *testing.T) {
	alpha := &scriptedSupervisor{
		order:  []string{"db", "web"},
		states: []engine.ProcessState{running("db"), running("web")},
		after:  []engine.ProcessState{running("db"), running("web")},
	}
	beta := &scriptedSupervisor{
		order:  []string{"api"},
		states: []engine.ProcessState{running("api")},
		after:  []engine.ProcessState{running("api")},
	}

	a := projectAction{verb: verbRestartAll, multi: true, refs: []checkoutRef{
		{ns: "alpha", eng: alpha},
		{ns: "beta", eng: beta},
	}}
	var said []string
	a.say = func(line string) { said = append(said, line) }
	a.poll, a.budget = time.Millisecond, time.Second
	a.run(context.Background())

	if got, want := strings.Join(alpha.restarts, " "), "db web"; got != want {
		t.Errorf("alpha restarted %q, want %q", got, want)
	}
	if got, want := strings.Join(beta.restarts, " "), "api"; got != want {
		t.Errorf("beta restarted %q, want %q", got, want)
	}
	if got, want := said[0], "重启全部：3 个服务（alpha 2 + beta 1）"; got != want {
		t.Errorf("the run said %q, want %q", got, want)
	}
	if got, want := said[len(said)-1], "重启完成：3/3 就绪"; got != want {
		t.Errorf("the run ended with %q, want %q", got, want)
	}
}

// TestARestartThatFailsNamesItsCheckout: a name is only half of what a reader
// needs when two checkouts are supervised, and the board's rows are the other
// half — the line has to be findable among them.
func TestARestartThatFailsNamesItsCheckout(t *testing.T) {
	alpha := &scriptedSupervisor{
		order:  []string{"web"},
		states: []engine.ProcessState{running("web")},
		fail:   map[string]error{"web": errors.New("engine: web is no longer supervised")},
	}
	beta := &scriptedSupervisor{
		order:  []string{"web"},
		states: []engine.ProcessState{running("web")},
		after:  []engine.ProcessState{running("web")},
	}

	a := projectAction{verb: verbRestartAll, multi: true, refs: []checkoutRef{
		{ns: "alpha", eng: alpha},
		{ns: "beta", eng: beta},
	}}
	var said []string
	a.say = func(line string) { said = append(said, line) }
	a.poll, a.budget = time.Millisecond, time.Second
	a.run(context.Background())

	if got := strings.Join(said, "\n"); !strings.Contains(got, "alpha/web 重启失败") {
		t.Errorf("the failure does not name its checkout:\n%s", got)
	}
	// The checkout that did come back is still counted, and the one that failed
	// is not: the summary is about what was asked for and did not happen.
	if got := said[len(said)-1]; got != "重启完成：1/1 就绪" {
		t.Errorf("the run ended with %q", got)
	}
}

// TestTheBuildSpansEveryCheckoutAndNamesTheOneThatFailed: a build is per
// checkout — one make invocation each, because the command and the binaries are
// a checkout's own — and a failure has to say which stack did not compile.
func TestTheBuildSpansEveryCheckoutAndNamesTheOneThatFailed(t *testing.T) {
	alphaCfg := loadCatalog(t, `version: 2
build:
  command: "/bin/echo compiling"
processes:
  web:
    port: none
`)
	betaCfg := loadCatalog(t, `version: 2
build:
  command: "/bin/sh -c exit1"
processes:
  web:
    port: none
`)
	engines := map[string]*engine.Engine{}
	for ns, cfg := range map[string]*svc.Config{"alpha": alphaCfg, "beta": betaCfg} {
		eng, err := engine.New(engine.Options{Config: cfg, Namespace: ns})
		if err != nil {
			t.Fatalf("engine %s: %v", ns, err)
		}
		defer eng.Close()
		engines[ns] = eng
	}

	r := &upRun{multi: true, checkouts: []*checkout{
		{target: svc.Target{Namespace: svc.Namespace{Name: "alpha"}}, names: []string{"web"}, eng: engines["alpha"]},
		{target: svc.Target{Namespace: svc.Namespace{Name: "beta"}}, names: []string{"web"}, eng: engines["beta"]},
	}}

	var said []string
	err := buildAll(r, func(line string) { said = append(said, line) })(context.Background())
	if err == nil {
		t.Fatal("a build that exited non-zero was reported as one that worked")
	}
	if !strings.Contains(err.Error(), "beta") {
		t.Errorf("the failure does not name the checkout: %v", err)
	}

	// Alpha's own build ran first, and its output is labelled with the checkout
	// it belongs to: two builds in one pane have to be told apart.
	said = said[:0]
	alphaOnly := &upRun{multi: true, checkouts: []*checkout{
		{target: svc.Target{Namespace: svc.Namespace{Name: "alpha"}}, names: []string{"web"}, eng: engines["alpha"]},
	}}
	if err := buildAll(alphaOnly, func(line string) { said = append(said, line) })(context.Background()); err != nil {
		t.Fatalf("build: %v", err)
	}
	if got := strings.Join(said, "\n"); !strings.Contains(got, "alpha: building 1 services") {
		t.Errorf("the build's own lines are not labelled with their checkout:\n%s", got)
	}
}
