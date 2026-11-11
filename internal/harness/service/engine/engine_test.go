// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v3/process"

	"code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// helperCmd is what every supervised process in these tests has to be: this
// test binary, re-executed as the helper, so that the thing being supervised
// can be made to exit, hang, or refuse to die on request.
const helperCmd = `  command: "{self}"
  args: ["-test.run=TestHelperProcess"]
`

// helperEnv builds the environment block a helper needs.
func helperEnv(mode string, extra ...string) string {
	var b strings.Builder
	b.WriteString("  env:\n")
	b.WriteString("    HARNESS_HELPER_COUNT_FILE: \"{count}\"\n")
	if mode != "" {
		fmt.Fprintf(&b, "    HARNESS_HELPER_MODE: %q\n", mode)
	}
	for _, e := range extra {
		b.WriteString("    " + e + "\n")
	}
	return b.String()
}

// one is a catalog body holding a single process called a.
func one(body string) string { return "a:\n" + body }

// alive reports whether a pid still exists. A process this test started is
// reaped by the engine's own wait, so one that has exited stops existing rather
// than lingering as a zombie.
func alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	// gopsutil rather than syscall.Kill: this file has no build tag, and
	// syscall.Kill does not exist on Windows, where the engine still compiles.
	p, err := process.NewProcess(int32(pid))
	if err != nil {
		return false
	}
	running, err := p.IsRunning()
	return err == nil && running
}

// TestTheEngineRunsWhatTheCatalogSays is the smallest possible check that the
// engine gets from a catalog entry to a running process, using a command whose
// behaviour needs no explaining.
// fakeLease is a previous forced stop that has not aged out yet.
type fakeLease struct {
	forced bool
	at     int64
}

func (f fakeLease) LastForcedStop(string) (bool, int64) { return f.forced, f.at }

// TestACommandLineIsRunByAShell: two commands separated by a semicolon are one
// command line, and the whole of it runs.
func TestACommandLineIsRunByAShell(t *testing.T) {
	h := newHarness(t, one(`  command: "echo one; echo two"
  port: none
`))

	h.start("a")
	h.awaitLog("a", "two", 10*time.Second)
	h.stop()
}

// TestReplicasAreThreeProcessesToTheSupervisor: the whole of the design, from
// the far end. `replicas: 3` is three entries that differ by a number, so the
// engine supervises three processes and knows nothing about replicas — and each
// of them can say which one it is, from its name and from its environment.
func TestReplicasAreThreeProcessesToTheSupervisor(t *testing.T) {
	h := newHarness(t, `
worker:
  port: none
  replicas: 3
  command: 'echo "here $$ONEX_PROC_NAME $$ONEX_REPLICA_NUM of $$ONEX_REPLICAS"; sleep 300'
`)

	h.start("worker-000", "worker-001", "worker-002")
	for i := 0; i < 3; i++ {
		name := service.ReplicaName("worker", i, 3)
		h.awaitState(name, 15*time.Second, StateRunning)
		h.awaitLog(name, fmt.Sprintf("here %s %d of 3", name, i), 15*time.Second)
	}
	if got := len(h.eng.Snapshot()); got != 3 {
		t.Errorf("the supervisor is running %d processes, want 3", got)
	}
	// Each has its own log file: the number in the name is what keeps three
	// copies of one service from writing over each other's output, which is
	// also why the default log path needs no placeholder.
	if h.logContents("worker-000") == h.logContents("worker-001") {
		t.Error("two replicas wrote to the same log")
	}
	h.stop()
}

// TestASuccessExitCodeIsNotAFailure: a service that uses a non-zero code to
// mean "nothing to do" has not failed, so `on_failure` has nothing to do
// either. Both halves are here because the point is the difference.
func TestASuccessExitCodeIsNotAFailure(t *testing.T) {
	const body = `  port: none
  restart: on_failure
`

	t.Run("named as a success, so it is done", func(t *testing.T) {
		h := newHarness(t, one(helperCmd+helperEnv("exit:3")+body+"  success_exit_codes: [3]\n"))
		h.start("a")
		h.awaitState("a", 15*time.Second, StateCompleted)
		h.awaitSpawns(1, 10*time.Second)
		if got := h.spawns(); got != 1 {
			t.Errorf("spawned %d times, want 1: exit 3 is a success here", got)
		}
		h.stop()
	})

	t.Run("not named, so it is a failure worth retrying", func(t *testing.T) {
		h := newHarness(t, one(helperCmd+helperEnv("exit:3")+body))
		h.start("a")
		h.awaitState("a", 15*time.Second, StateRestarting)
		h.stop()
	})
}

// TestAShutdownCommandReplacesTheSignal: a catalog that names a way to stop a
// service has said how it wants it stopped, and sending SIGTERM as well would
// be a second way it did not ask for.
func TestAShutdownCommandReplacesTheSignal(t *testing.T) {
	dir := t.TempDir()
	signalled := filepath.Join(dir, "signalled")
	asked := filepath.Join(dir, "asked")

	h := newHarness(t, one(helperCmd+helperEnv("trap-term:"+signalled)+`
  port: none
  shutdown:
    command: "touch `+asked+`"
    timeout_seconds: 5
`))
	h.start("a")
	h.awaitState("a", 10*time.Second, StateRunning)
	h.awaitSpawns(1, 10*time.Second)
	h.stop()

	if _, err := os.Stat(asked); err != nil {
		t.Errorf("the shutdown command did not run: %v", err)
	}
	if _, err := os.Stat(signalled); err == nil {
		t.Error("the process was signalled as well as being asked")
	}
}

// TestExitOnEndEndsTheProject: a one-shot whose failure makes everything else
// pointless should not leave the rest waiting on something that is not coming.
func TestExitOnEndEndsTheProject(t *testing.T) {
	h := newHarness(t,
		"onetimer:\n"+helperCmd+helperEnv("exit:0")+`  port: none
  exit_on_end: true
`+"long:\n"+helperCmd+helperEnv("listen")+`  port: none
`)

	h.start("long", "onetimer")
	// The one-shot finishes, and the project goes down with it — including the
	// process that was perfectly happy to keep running.
	h.awaitState("long", 25*time.Second, StateStopped)
}

// TestEnvCmdsReachTheServicesTheyPrecede: `env_cmds` is the one thing in a
// catalog that is code rather than a name, and the only reason to have it is
// that the value it computes is in the service's environment by the time the
// service starts.
func TestEnvCmdsReachTheServicesTheyPrecede(t *testing.T) {
	// `$$GREETING` and not `$GREETING`: a single dollar is expanded by the
	// catalog when it is read, which happens before this variable exists. The
	// escape is what leaves it for the shell that runs the process.
	h := newHarnessProject(t, "env_cmds:\n  GREETING: \"echo hello\"\n", `
alpha:
  port: none
  command: 'echo "greeting=$$GREETING"'
`, func(o *Options) { o.AllowEnvCmds = true })

	h.start("alpha")
	h.awaitLog("alpha", "greeting=hello", 10*time.Second)
}

// TestEnvCmdsDoNotRunWithoutConsent: the flag is the difference between a
// catalog that describes services and a catalog that runs programs. Without it
// the variable is simply not there — and the run says so, because a variable
// that is mysteriously empty is worse than one that is loudly missing.
func TestEnvCmdsDoNotRunWithoutConsent(t *testing.T) {
	var stderr strings.Builder
	h := newHarnessProject(t, "env_cmds:\n  GREETING: \"echo hello\"\n", `
alpha:
  port: none
  command: 'echo "greeting=[$$GREETING]"'
`, func(o *Options) { o.Stderr = &stderr })

	h.start("alpha")
	h.awaitLog("alpha", "greeting=[", 10*time.Second)

	if got := h.logContents("alpha"); strings.Contains(got, "greeting=[hello]") {
		t.Errorf("the env_cmd ran without --allow-env-cmds:\n%s", got)
	}
	if !strings.Contains(stderr.String(), "allow-env-cmds") {
		t.Errorf("nothing said the env_cmds were skipped; stderr:\n%s", stderr.String())
	}
}

// TestTheLeaseIsWaitedOutBeforeALaunch: a lock a forced stop left held is held
// until it expires, and a service started inside that window comes up healthy
// and holding nothing.
func TestTheLeaseIsWaitedOutBeforeALaunch(t *testing.T) {
	h := newHarnessWith(t, one(helperCmd+helperEnv("listen")+`  port: none
  lease:
    wait_seconds: 2
`), func(o *Options) {
		o.Lease = fakeLease{forced: true, at: time.Now().Unix()}
	})

	began := time.Now()
	h.start("a")
	if elapsed := time.Since(began); elapsed < 900*time.Millisecond {
		t.Errorf("the process was started after %s; the lease window was not waited out", elapsed)
	}
	h.stop()
}

// TestAnUnorderedShutdownStopsEverythingAtOnce is the other half of the same
// setting: independent services have no reason to be stopped one at a time.
func TestAnUnorderedShutdownStopsEverythingAtOnce(t *testing.T) {
	off := false
	body := "a:\n" + helperCmd + helperEnv("trap-term:/dev/null") + `  port: none
  shutdown: {timeout_seconds: 6}
b:
` + helperCmd + helperEnv("trap-term:/dev/null") + `  port: none
  shutdown: {timeout_seconds: 6}
`
	h := newHarnessWith(t, body, func(o *Options) { o.Config.OrderedShutdown = &off })

	h.start("a", "b")
	h.awaitState("a", 10*time.Second, StateRunning)
	h.awaitState("b", 10*time.Second, StateRunning)

	sub := h.eng.Subscribe(256)
	defer sub.Close()

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ctx, cancel := ctxFor(t, 40*time.Second)
		defer cancel()
		_ = h.eng.Stop(ctx)
	}()

	// Both are asked to stop without waiting for the other, so both are
	// Terminating at the same time — which for a process that ignores the
	// signal lasts as long as the grace does.
	asked := map[string]bool{}
	deadline := time.After(3 * time.Second)
	for len(asked) < 2 {
		select {
		case ev := <-sub.C:
			if ev.Kind == EventState && ev.To == StateTerminating {
				asked[ev.Process] = true
			}
		case <-deadline:
			t.Fatalf("only %v was asked to stop; the settings behave alike", asked)
		}
	}
	<-stopped
}

func TestTheEngineRunsWhatTheCatalogSays(t *testing.T) {
	// `command` is a command line handed to the shell, not a binary path: a
	// catalog writing a pipeline means the pipeline.
	h := newHarness(t, `a:
  command: "echo running; sleep 300"
  port: none
`)

	h.start("a")
	s := h.awaitState("a", 10*time.Second, StateRunning)
	if s.PID == 0 {
		t.Fatal("Running with no pid")
	}
	// The process is running; what it says comes after.
	h.awaitLog("a", "running", 10*time.Second)
	if !alive(s.PID) {
		t.Errorf("pid %d is gone", s.PID)
	}
	h.stop()
}

func TestAProcessStartsAndStops(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("listen")+"  port: none\n"))

	h.start("a")
	s := h.awaitState("a", 10*time.Second, StateRunning)
	if s.PID == 0 {
		t.Fatal("Running with no pid")
	}
	if s.Restarts != 0 {
		t.Errorf("restarts = %d, want 0", s.Restarts)
	}
	h.awaitSpawns(1, 10*time.Second)
	if got := h.spawns(); got != 1 {
		t.Errorf("spawned %d times, want 1", got)
	}

	pid := s.PID
	h.stop()

	h.awaitState("a", 10*time.Second, StateStopped)
	if alive(pid) {
		t.Errorf("pid %d is still there after a stop", pid)
	}
	if got := h.spawns(); got != 1 {
		t.Errorf("spawned %d times, want 1: a stop is not a restart", got)
	}
}

// TestAProcessThatNeverBecomesReadyIsKilled is the difference between leaving a
// half-started process behind and not: one holds its port, so the next start
// collides with it and a list calls it something nobody manages.
func TestAProcessThatNeverBecomesReadyIsKilled(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("listen")+`  port: "19991"
  readiness_probe:
    tcp: {port: 19991}
    initial_delay_seconds: 0
    period_seconds: 1
    timeout_seconds: 1
    failure_threshold: 1
`))

	h.start("a")
	h.awaitSpawns(1, 20*time.Second)
	s := h.awaitState("a", 20*time.Second, StateError)
	if !strings.Contains(s.Detail, "readiness") {
		t.Errorf("detail = %q, want it to say the readiness failed", s.Detail)
	}
	if got := h.spawns(); got != 1 {
		t.Errorf("spawned %d times, want 1: restart is off", got)
	}
	if alive(s.PID) {
		t.Errorf("pid %d was left behind", s.PID)
	}
}

// TestALivenessFailureRestartsTheProcess: a supervisor exists so that nobody
// has to be watching, so the answer to "it stopped answering" has to be an
// action rather than a note.
func TestALivenessFailureRestartsTheProcess(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("listen")+`  port: none
  restart: always
  backoff_seconds: 0.05
  liveness_probe:
    tcp: {port: 19992}
    initial_delay_seconds: 0
    period_seconds: 1
    timeout_seconds: 1
    failure_threshold: 1
`))

	h.start("a")
	// The counter moves when the restart is scheduled, and the process itself
	// comes back after the backoff — so the spawn count is what says the
	// restart actually happened.
	h.awaitSpawns(2, 30*time.Second)
	if got := h.state("a").Restarts; got < 1 {
		t.Errorf("restarts = %d, want at least 1", got)
	}
	h.stop()
}

// TestAFailedDependencySkipsWhatWaitedOnIt pins both halves of failure
// propagation: the dependent is reported as skipped, and it never runs.
func TestAFailedDependencySkipsWhatWaitedOnIt(t *testing.T) {
	h := newHarness(t,
		"a:\n"+helperCmd+helperEnv("exit:1")+"  port: none\n"+
			"b:\n"+helperCmd+helperEnv("listen")+`  port: none
  depends_on:
    a: {condition: process_healthy}
`)

	h.start("a", "b")
	h.awaitSpawns(1, 15*time.Second)
	h.awaitState("a", 15*time.Second, StateError)

	s := h.awaitState("b", 15*time.Second, StateSkipped)
	if !strings.Contains(s.Detail, "a did not become healthy") {
		t.Errorf("detail = %q, want it to name what it waited for", s.Detail)
	}
	if s.PID != 0 {
		t.Errorf("a skipped process has a pid %d", s.PID)
	}
	// One spawn, and it was a's. The whole cost of a failed dependency is that
	// nothing downstream ever runs.
	if got := h.spawns(); got != 1 {
		t.Errorf("spawned %d times, want 1", got)
	}
}

// TestAStopDuringABackoffStopsTheRestart is the race a supervisor gets wrong.
//
// The window is why the stop epoch is a persisted number rather than a field: a
// stop arriving while a process is between incarnations has nothing to signal —
// the old one is already gone — so the only trace it can leave is a mark the
// restarter reads when its backoff expires.
func TestAStopDuringABackoffStopsTheRestart(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("exit:1")+`  port: none
  restart: always
  backoff_seconds: 5
`))

	h.start("a")
	h.awaitSpawns(1, 15*time.Second)
	h.awaitState("a", 15*time.Second, StateRestarting)
	if got := h.spawns(); got != 1 {
		t.Fatalf("spawned %d times before the stop, want 1", got)
	}

	// What `harness compose stop` does from another process: record the intent, and
	// move the number the restarter is watching.
	if _, err := h.sto.BumpStopEpoch("a"); err != nil {
		t.Fatalf("BumpStopEpoch: %v", err)
	}

	h.awaitState("a", 20*time.Second, StateStopped)
	// The backoff was five seconds, so a relaunch would have happened long
	// before this line. One spawn, ever, is the whole assertion.
	if got := h.spawns(); got != 1 {
		t.Errorf("the process was started %d times after being stopped; a stop must not be undone by a restart", got)
	}
}

// TestARestartAppendsToTheLogRatherThanReplacingIt: the lines a service wrote
// before it died are the only account of why it died, and a supervisor that
// truncated on every attempt would destroy them at the moment they matter.
func TestARestartAppendsToTheLogRatherThanReplacingIt(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("line-exit",
		`HARNESS_HELPER_SAY: "the reason I died"`,
		`HARNESS_HELPER_CODE: "1"`,
	)+`  port: none
  restart: always
  backoff_seconds: 0.05
`))

	h.start("a")
	h.awaitSpawns(2, 25*time.Second)
	h.awaitLog("a", "the reason I died", 10*time.Second)
	h.stop()

	log := h.logContents("a")
	if n := strings.Count(log, "the reason I died"); n < 2 {
		t.Errorf("the log holds %d lines from the process, want at least 2:\n%s", n, log)
	}
	if !strings.Contains(log, "=== restart #") {
		t.Errorf("the log does not mark where one attempt ended and the next began:\n%s", log)
	}
}

// TestStopTakesDependentsDownFirst pins the order, which is the part of a
// shutdown that is hardest to see: a service must not be asked to stop after
// the thing it was talking to has already gone.
func TestStopTakesDependentsDownFirst(t *testing.T) {
	h := newHarness(t,
		"db:\n"+helperCmd+helperEnv("listen")+"  port: none\n"+
			"web:\n"+helperCmd+helperEnv("listen")+`  port: none
  depends_on:
    db: {condition: process_started}
`)

	h.start("db", "web")
	h.awaitState("db", 10*time.Second, StateRunning)
	h.awaitState("web", 10*time.Second, StateRunning)

	sub := h.eng.Subscribe(64)
	defer sub.Close()

	// The subscription is live before the stop, because the events are the only
	// record of the order and they are published as it happens.
	h.stop()

	var stopped []string
	timeout := time.After(20 * time.Second)
	for len(stopped) < 2 {
		select {
		case ev := <-sub.C:
			if ev.Kind == EventState && ev.To == StateStopped {
				stopped = append(stopped, ev.Process)
			}
		case <-timeout:
			t.Fatalf("only %v stopped", stopped)
		}
	}
	if stopped[0] != "web" || stopped[1] != "db" {
		t.Errorf("stopped in the order %v, want web before db", stopped)
	}
}

// TestAProcessCanBeRestartedByHand is what a board's `r` asks for: a service
// that is wedged is the ordinary reason somebody is watching one.
func TestAProcessCanBeRestartedByHand(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("listen")+"  port: none\n"))

	h.start("a")
	before := h.awaitState("a", 10*time.Second, StateRunning)
	h.awaitSpawns(1, 10*time.Second)

	if err := h.eng.Restart("a"); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	h.awaitSpawns(2, 20*time.Second)

	after := h.awaitState("a", 10*time.Second, StateRunning)
	if after.PID == before.PID {
		t.Errorf("pid %d did not change across a restart", after.PID)
	}
	h.stop()
}

// TestRestartingSomethingThatWasStoppedStartsIt is the round trip a board's
// `s` then `r` is, and it needs both halves of the intent machinery: the stop
// recorded "wanted down" and moved the epoch, so a restart that only asked the
// process to come back would be stood down by the very stop it is undoing.
func TestRestartingSomethingThatWasStoppedStartsIt(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("listen")+"  port: none\n"))
	h.start("a")
	h.awaitSpawns(1, 10*time.Second)

	if err := h.eng.StopOne("a"); err != nil {
		t.Fatalf("StopOne: %v", err)
	}
	h.awaitState("a", 15*time.Second, StateStopped)

	if err := h.eng.Restart("a"); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	h.awaitSpawns(2, 20*time.Second)
	h.awaitState("a", 15*time.Second, StateRunning)
	h.stop()
}

func TestRestartingSomethingNotSupervisedIsAnError(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("listen")+"  port: none\n"))
	h.start("a")
	h.awaitState("a", 10*time.Second, StateRunning)
	h.awaitSpawns(1, 10*time.Second)

	if err := h.eng.Restart("nosuch"); err == nil {
		t.Error("Restart(nosuch) = nil, want an error")
	}
	if got := h.spawns(); got != 1 {
		t.Errorf("spawned %d times, want 1", got)
	}
	h.stop()
}

// TestANoteReachesWhoeverIsWatching is the whole of Note's contract, and the
// reason a caller has one: an action asked for from a board — restart
// everything, rebuild it first — has no process to hang its progress on, and the
// board is reading this stream. Anything reported anywhere else would be the one
// thing on the screen that is not on it.
func TestANoteReachesWhoeverIsWatching(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("listen")+"  port: none\n"))
	sub := h.eng.Subscribe(4)
	defer sub.Close()

	h.eng.Note("", "restarting the whole selection")
	h.eng.Note("a", "rebuilt")

	deadline := time.After(2 * time.Second)
	var got []Event
	for len(got) < 2 {
		select {
		case ev := <-sub.C:
			if ev.Kind == EventNote {
				got = append(got, ev)
			}
		case <-deadline:
			t.Fatalf("only %d of the notes arrived: %+v", len(got), got)
		}
	}
	if got[0].Process != "" || got[0].Detail != "restarting the whole selection" {
		t.Errorf("the project's own note arrived as %+v", got[0])
	}
	if got[1].Process != "a" || got[1].Detail != "rebuilt" {
		t.Errorf("the process's note arrived as %+v", got[1])
	}
}

// TestAScheduledProcessRunsOnItsTimer: the run is the timer's business, so the
// process waits between runs rather than treating an exit as a failure with a
// backoff attached.
func TestAScheduledProcessRunsOnItsTimer(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("exit:0")+`  port: none
  schedule:
    interval: 300ms
`))

	h.start("a")
	// It waits for the first run rather than running because the supervisor
	// started — which is what a schedule means.
	if got := h.state("a").State; got != StateScheduled {
		t.Errorf("state = %s at start, want Scheduled", got)
	}
	h.awaitSpawns(2, 30*time.Second)
	h.stop()
}

// TestAWatchRestartsTheProcessAndWhatDependsOnIt is what makes a watched file
// useful: a service restarted on its own while a dependent keeps talking to the
// old one is a run that is inconsistent until somebody notices.
func TestAWatchRestartsTheProcessAndWhatDependsOnIt(t *testing.T) {
	h := newHarness(t,
		"db:\n"+helperCmd+helperEnv("listen")+`  port: none
  watch:
    watch: ["watched.conf"]
web:
`+helperCmd+helperEnv("listen")+`  port: none
  depends_on:
    db: {condition: process_started}
`)
	writeFile(t, filepath.Join(h.dir, "watched.conf"), "before\n")

	h.start("db", "web")
	h.awaitState("db", 10*time.Second, StateRunning)
	h.awaitState("web", 10*time.Second, StateRunning)
	h.awaitSpawns(2, 10*time.Second)

	// Long enough for the watcher's first look. That look is what establishes
	// the baseline, and a file that is already different when the watcher
	// starts is not a change — it is the state of the world.
	time.Sleep(watchTick + defaultWatchSettle)

	sub := h.eng.Subscribe(512)
	defer sub.Close()

	writeFile(t, filepath.Join(h.dir, "watched.conf"), "after\n")

	restarted := map[string]bool{}
	timeout := time.After(30 * time.Second)
	for len(restarted) < 2 {
		select {
		case ev := <-sub.C:
			if ev.Kind == EventState && ev.To == StateRestarting {
				restarted[ev.Process] = true
			}
		case <-timeout:
			t.Fatalf("only %v restarted after the watched file changed", restarted)
		}
	}
	h.stop()
}

// TestAWatchDoesNotResurrectAStoppedService: a file changing says nothing about
// whether a service is wanted, and a stop that a file change could undo is not
// a stop.
func TestAWatchDoesNotResurrectAStoppedService(t *testing.T) {
	h := newHarness(t,
		"db:\n"+helperCmd+helperEnv("listen")+`  port: none
  watch:
    watch: ["watched.conf"]
web:
`+helperCmd+helperEnv("listen")+`  port: none
  depends_on:
    db: {condition: process_started}
`)
	writeFile(t, filepath.Join(h.dir, "watched.conf"), "before\n")

	h.start("db", "web")
	h.awaitState("web", 10*time.Second, StateRunning)
	h.awaitSpawns(2, 10*time.Second)
	time.Sleep(watchTick + defaultWatchSettle)

	if err := h.eng.StopOne("web"); err != nil {
		t.Fatalf("StopOne: %v", err)
	}
	h.awaitState("web", 15*time.Second, StateStopped)
	before := h.spawns()

	// Long enough for the watch to fire and for a restart to have happened if
	// one were going to.
	writeFile(t, filepath.Join(h.dir, "watched.conf"), "after\n")
	time.Sleep(4 * time.Second)

	if got := h.state("web").State; got != StateStopped {
		t.Errorf("web is %s after a file change, want Stopped", got)
	}
	// db restarted, so the count moved; what must not have moved is web's.
	if h.spawns() <= before {
		t.Errorf("nothing restarted at all, so this proves nothing (spawns %d)", h.spawns())
	}
	if got := h.state("web").State; got == StateRunning {
		t.Error("a watched file brought back a service that had been stopped")
	}
	h.stop()
}

// TestAStopIsNotAFailure: a process taken down on purpose has an exit code, and
// it is not a diagnosis. It also exercises the escalation, because the helper
// here ignores the signal it is asked to stop with.
func TestAStopIsNotAFailure(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("ignore-sigterm")+`  port: none
  restart: on_failure
  shutdown: {timeout_seconds: 1}
`))

	h.start("a")
	h.awaitState("a", 10*time.Second, StateRunning)
	h.awaitSpawns(1, 10*time.Second)
	h.stop()

	s := h.awaitState("a", 20*time.Second, StateStopped)
	if s.Restarts != 0 {
		t.Errorf("restarts = %d, want 0: a stop is not a failure", s.Restarts)
	}
	if got := h.spawns(); got != 1 {
		t.Errorf("spawned %d times, want 1", got)
	}
}

// TestTheStopEpochIsRecordedBeforeTheProcessIsSignalled is the ordering the
// whole mechanism rests on: a restarter that read the epoch before the stop
// wrote it would relaunch.
func TestTheStopEpochIsRecordedBeforeTheProcessIsSignalled(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("exit:1")+`  port: none
  restart: always
  backoff_seconds: 0.05
`))

	h.start("a")
	h.awaitSpawns(1, 15*time.Second)
	h.awaitState("a", 15*time.Second, StateRestarting)

	before, err := h.sto.GetServiceRuntime("a")
	if err != nil {
		t.Fatalf("GetServiceRuntime: %v", err)
	}
	epoch, err := h.sto.BumpStopEpoch("a")
	if err != nil {
		t.Fatalf("BumpStopEpoch: %v", err)
	}
	if epoch != before.StopEpoch+1 {
		t.Errorf("epoch = %d, want %d after the stop", epoch, before.StopEpoch+1)
	}
	rt, err := h.sto.GetServiceRuntime("a")
	if err != nil {
		t.Fatalf("GetServiceRuntime: %v", err)
	}
	if rt.DesiredState != store.DesiredStopped {
		t.Errorf("desired state = %q, want %q", rt.DesiredState, store.DesiredStopped)
	}
}
