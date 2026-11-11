// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
)

// awaitRestarts waits for n processes to enter Restarting, and reports which
// ones did.
func (h *harness) awaitRestarts(n int, within time.Duration) map[string]bool {
	h.t.Helper()
	sub := h.eng.Subscribe(1024)
	defer sub.Close()

	seen := map[string]bool{}
	deadline := time.After(within)
	for len(seen) < n {
		select {
		case ev := <-sub.C:
			if ev.Kind == EventState && ev.To == StateRestarting {
				seen[ev.Process] = true
			}
		case <-deadline:
			return seen
		}
	}
	return seen
}

// settled hands back control once the watcher has taken its first look: that
// look establishes the baseline, and a file that is already different when the
// watcher starts is the state of the world rather than a change.
func (h *harness) settledBaseline() {
	h.t.Helper()
	time.Sleep(watchTick + defaultWatchSettle)
}

// TestAWatchIgnoresWhatIsNeverSource: a watch over a checkout is meant to
// notice source. Walking .git, node_modules or a build directory to find out
// that something in them changed is work whose only outcome is a restart nobody
// wanted — and on a large tree it is the difference between a watch that is
// free and one that eats a core.
func TestAWatchIgnoresWhatIsNeverSource(t *testing.T) {
	h := newHarness(t,
		"api:\n"+helperCmd+helperEnv("listen")+`  port: none
  watch:
    watch: ["**"]
`)
	writeFile(t, filepath.Join(h.dir, "src", "main.go"), "package main\n")

	h.start("api")
	h.awaitState("api", 10*time.Second, StateRunning)
	h.awaitSpawns(1, 10*time.Second)
	h.settledBaseline()

	before := h.spawns()
	for _, ignored := range []string{
		"node_modules/pkg/index.js",
		"vendor/example.com/x/x.go",
		".git/HEAD",
		"build/out.bin",
		"output.log",
	} {
		writeFile(t, filepath.Join(h.dir, ignored), "changed\n")
	}
	// Then something that is source, so that the test proves the watch works at
	// all rather than that it is deaf.
	h.awaitRestarts(1, 15*time.Second)
	if got := h.spawns(); got != before {
		t.Errorf("a change under an ignored directory restarted the process (spawns %d → %d)", before, got)
	}

	writeFile(t, filepath.Join(h.dir, "src", "main.go"), "package main // changed\n")
	if got := h.awaitRestarts(1, 15*time.Second); len(got) == 0 {
		t.Fatalf("a change to a watched file restarted nothing (spawns %d)", h.spawns())
	}
}

// TestTheDefaultExcludesCanBeTurnedOff: the rule is a good default and not a
// fact about the world. A tree that keeps something it cares about in
// node_modules — vendored source, a generated client — says so.
func TestTheDefaultExcludesCanBeTurnedOff(t *testing.T) {
	h := newHarness(t,
		"api:\n"+helperCmd+helperEnv("listen")+`  port: none
  watch:
    watch: ["**"]
    disable_default_excludes: true
`)
	writeFile(t, filepath.Join(h.dir, "node_modules", "pkg", "index.js"), "one\n")

	h.start("api")
	h.awaitState("api", 10*time.Second, StateRunning)
	h.awaitSpawns(1, 10*time.Second)
	h.settledBaseline()

	writeFile(t, filepath.Join(h.dir, "node_modules", "pkg", "index.js"), "two\n")
	if got := h.awaitRestarts(1, 15*time.Second); len(got) == 0 {
		t.Fatal("a change under node_modules was ignored even though the defaults were off")
	}
}

// TestAWatchCanSkipTheCascade: the cascade is the default because a dependent
// left talking to a service that has been replaced is the inconsistency a watch
// exists to avoid. A process that says otherwise gets the narrower behaviour:
// only it restarts.
func TestAWatchCanSkipTheCascade(t *testing.T) {
	h := newHarness(t,
		"db:\n"+helperCmd+helperEnv("listen")+`  port: none
  watch:
    watch: ["watched.conf"]
    cascade: false
web:
`+helperCmd+helperEnv("listen")+`  port: none
  depends_on:
    db: {condition: process_started}
`)
	writeFile(t, filepath.Join(h.dir, "watched.conf"), "before\n")

	h.start("db", "web")
	h.awaitState("web", 10*time.Second, StateRunning)
	h.awaitSpawns(2, 10*time.Second)
	h.settledBaseline()

	before := h.spawns()
	writeFile(t, filepath.Join(h.dir, "watched.conf"), "after\n")

	restarted := h.awaitRestarts(1, 15*time.Second)
	if !restarted["db"] {
		t.Fatalf("the watched process did not restart: %v", restarted)
	}
	// A moment for a cascade that should not be coming.
	time.Sleep(3 * time.Second)
	if restarted["web"] {
		t.Error("the dependent restarted although cascade was off")
	}
	if got := h.spawns(); got != before+1 {
		t.Errorf("spawns went %d → %d, want exactly one restart", before, got)
	}
}

// TestABurstOfChangesIsOneRestart: an editor save, a `git checkout` and a build
// each write several files in a row. Restarting for each of them is a service
// that spends its time starting rather than serving.
func TestABurstOfChangesIsOneRestart(t *testing.T) {
	h := newHarness(t,
		"api:\n"+helperCmd+helperEnv("listen")+`  port: none
  watch:
    watch: ["watched.conf"]
    debounce_seconds: 0.7
`)
	file := filepath.Join(h.dir, "watched.conf")
	writeFile(t, file, "before\n")

	h.start("api")
	h.awaitState("api", 10*time.Second, StateRunning)
	h.awaitSpawns(1, 10*time.Second)
	h.settledBaseline()

	before := h.spawns()
	for i, body := range []string{"one", "two", "three"} {
		writeFile(t, file, body+"\n")
		if i < 2 {
			time.Sleep(100 * time.Millisecond)
		}
	}

	if got := h.awaitRestarts(1, 15*time.Second); len(got) == 0 {
		t.Fatal("the burst restarted nothing")
	}
	// Long enough for the rest of the burst to have fired if it were going to.
	time.Sleep(4 * time.Second)
	if got, want := h.spawns(), before+1; got != want {
		t.Errorf("spawns went %d → %d after a three-write burst, want %d", before, got, want)
	}
}

// TestFlapDetectionCountsRestartsInAWindow: the detector is the whole of the
// rule, so it is worth testing where it can be observed exactly.
func TestFlapDetectionCountsRestartsInAWindow(t *testing.T) {
	f := newFlapDetector()
	base := time.Now()

	for i := 1; i < flapThreshold; i++ {
		if f.record("api", base.Add(time.Duration(i)*time.Second)) {
			t.Fatalf("flapping after %d restarts, want %d", i, flapThreshold)
		}
	}
	if !f.record("api", base.Add(time.Duration(flapThreshold)*time.Second)) {
		t.Fatalf("not flapping after %d restarts in %s", flapThreshold, flapWindow)
	}

	// The window slides: restarts older than it do not count towards the next
	// verdict, and one every window is one every window.
	f.forget("api")
	spread := flapWindow / time.Duration(flapThreshold)
	for i := 0; i < flapThreshold; i++ {
		if f.record("api", base.Add(time.Duration(i)*spread*2)) {
			t.Fatal("a restart every two windows was called a flap")
		}
	}
	// And a process's history is its own.
	if f.record("other", base) {
		t.Error("one process's restarts counted against another's")
	}
}

// TestAProcessThatRestartsItselfLosesItsWatch: the loop this guards against is
// a process that builds into a directory it also watches. Each restart really
// does write the files that trigger the next one, so the rate is the only
// signal there is — and once the watch is taken away, the message has to say
// what happened and what to do, because nothing else will.
func TestAProcessThatRestartsItselfLosesItsWatch(t *testing.T) {
	// Three restarts in ten seconds: the rule is unchanged, only its numbers,
	// so that the test takes ten seconds rather than a minute. The cycle below
	// is about two seconds — restart, write, notice, settle — which is as fast
	// as a one-second poll can make it.
	shorten(t, 3, 20*time.Second)

	// The process writes into the tree it watches, over and over. It is the loop
	// this guards against written out in one line: a build whose output is
	// inside the directory it watches does exactly this, without meaning to.
	h := newHarness(t,
		"api:\n  command: 'while true; do sleep 1.5; touch "+"{dir}/build/out.txt"+`; done'
  port: none
  watch:
    watch: ["build/*"]
    debounce_seconds: 0.3
`)
	if err := os.MkdirAll(filepath.Join(h.dir, "build"), 0o755); err != nil {
		t.Fatal(err)
	}

	sub := h.eng.Subscribe(1024)
	defer sub.Close()

	h.start("api")
	h.awaitState("api", 10*time.Second, StateRunning)

	// It restarts itself until the watch is withdrawn; what is asserted is that
	// the withdrawal happens at all, and that it is said out loud. The saying is
	// a note rather than a state, because the process is Running: it is the
	// supervision of it that has changed, not it.
	deadline := time.After(60 * time.Second)
	var note Event
	for note.Detail == "" {
		select {
		case ev := <-sub.C:
			if ev.Kind == EventNote && strings.Contains(ev.Detail, "watching this process is off") {
				note = ev
			}
		case <-deadline:
			t.Fatalf("the watch was never withdrawn after %d restarts", flapThreshold)
		}
	}
	// The process is named by the event rather than by the sentence, which is
	// what lets every front end prefix a note the same way.
	if note.Process != "api" {
		t.Errorf("the note is attributed to %q, want api", note.Process)
	}
	if !strings.Contains(note.Detail, "20s") {
		t.Errorf("the message does not say over what span: %q", note.Detail)
	}
	if !strings.Contains(note.Detail, "exclude") {
		t.Errorf("the message does not say what to do about it: %q", note.Detail)
	}

	// And the restarts stop: a suspended watch stays suspended.
	settled := h.spawns()
	time.Sleep(4 * time.Second)
	if got := h.spawns(); got != settled {
		t.Errorf("the process kept restarting after its watch was withdrawn (%d → %d)", settled, got)
	}
}

// TestAScheduledProcessCanAlsoRunWhenTheSupervisorStarts: waiting for the first
// tick is right for a job that runs every hour, and wrong for one whose point is
// "and also when the machine comes up". run_on_start is that sentence.
func TestAScheduledProcessCanAlsoRunWhenTheSupervisorStarts(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("exit:0")+`  port: none
  schedule:
    interval: 300ms
    run_on_start: true
`))

	h.start("a")
	h.awaitSpawns(1, 10*time.Second)
	h.stop()
}

// TestATimezoneIsReadAsTheCronZone: a job that runs at 09:00 means 09:00 where
// the workday is. The zone is checked by what the expression parses to rather
// than by when the job runs, which is the same fact without the wait.
func TestATimezoneIsReadAsTheCronZone(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Skipf("this machine has no zone database: %v", err)
	}
	s, err := newSchedule(&service.ScheduleSpec{Cron: "0 9 * * *", Timezone: "Asia/Shanghai"})
	if err != nil {
		t.Fatalf("newSchedule: %v", err)
	}

	// Next(now) answers in the zone the expression was written in, so the hour
	// it names is the hour in Shanghai — not this machine's midnight, which is
	// what a zone that was quietly dropped would answer.
	from := time.Date(2026, 3, 4, 0, 30, 0, 0, time.UTC)
	next := s.spec.Next(from)
	if h := next.In(shanghai).Hour(); h != 9 {
		t.Errorf("next run is %s = %02d:00 in Asia/Shanghai, want 09:00", next, h)
	}

	// And a zone the machine does not know is refused at load rather than
	// silently replaced by the machine's own.
	if _, err := newSchedule(&service.ScheduleSpec{Cron: "0 9 * * *", Timezone: "Mars/Olympus"}); err == nil {
		t.Error("an unknown zone was accepted")
	}
}

// TestNoDepsStartsWhatWasNamedWithoutWaiting: the edges are still declared, they
// are simply not a reason to wait — which is what starting one service against a
// stack that is already running requires.
func TestNoDepsStartsWhatWasNamedWithoutWaiting(t *testing.T) {
	// The dependency runs forever, so the condition the dependent waits for is
	// one that will never hold: "started anyway" is then the only way it can be
	// running at all.
	body := helperCmd + helperEnv("listen") + "  port: none\n"
	catalog := "ready:\n" + body + `after:
` + body + `  depends_on:
    ready: {condition: process_completed_successfully}
`

	t.Run("waiting, as declared", func(t *testing.T) {
		h := newHarnessProject(t, "", catalog, nil)

		// Start is called without waiting for it to return, because it does not
		// return: a process whose dependency will never be satisfied is exactly
		// the thing `Start` waits on, which is the behaviour this asserts.
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		go func() { _ = h.eng.Start(ctx, []string{"ready", "after"}) }()

		// Long enough that anything which was going to start would have.
		time.Sleep(3 * time.Second)
		if got := h.state("ready").State; got != StateRunning {
			t.Fatalf("ready is %s, want Running", got)
		}
		if got := h.state("after").State; got != StatePending {
			t.Errorf("after is %s, want Pending while its dependency has not finished", got)
		}
	})

	t.Run("not waiting, because the caller said so", func(t *testing.T) {
		h := newHarnessProject(t, "", catalog, func(o *Options) { o.NoDeps = true })
		h.start("ready", "after")

		h.awaitState("after", 15*time.Second, StateRunning)
		if got := h.state("ready").State; got != StateRunning {
			t.Errorf("ready is %s, want it started too", got)
		}
	})
}

// TestPauseStopsTheProcessAndTheSupervision: SIGSTOP keeps everything the process
// holds, and the supervisor has to stop watching it too — a liveness probe
// against a process the kernel is not running fails, and a restart on that basis
// would undo the pause immediately.
func TestPauseStopsTheProcessAndTheSupervision(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("listen")+`  port: none
`))

	h.start("a")
	h.awaitState("a", 15*time.Second, StateRunning)
	pid := h.state("a").PID

	if err := h.eng.Pause("a"); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	if !h.state("a").Paused {
		t.Fatal("the engine does not say the process is paused")
	}
	// SIGSTOP is a real stop: the process is still there, and this is what says
	// so rather than the state machine's opinion of it.
	if !stopped(pid) {
		t.Errorf("process %d is still being scheduled after a pause", pid)
	}

	// A pause is not a stop: nothing restarted, and the pid is the same one.
	time.Sleep(2 * time.Second)
	if got := h.state("a").State; got != StateRunning {
		t.Errorf("state = %s while paused, want Running", got)
	}
	if got := h.state("a").PID; got != pid {
		t.Errorf("pid changed from %d to %d across a pause", pid, got)
	}

	if err := h.eng.Unpause("a"); err != nil {
		t.Fatalf("Unpause: %v", err)
	}
	if h.state("a").Paused {
		t.Error("the engine still says the process is paused")
	}
	if stopped(pid) {
		t.Errorf("process %d is still stopped after an unpause", pid)
	}
	// Saying it twice is not an error and not a second pause.
	if err := h.eng.Unpause("a"); err != nil {
		t.Errorf("Unpause twice: %v", err)
	}
	h.stop()
}

// TestAStopReachesAPausedProcess: signals to a stopped process are not delivered
// until it is continued, so a stop that did not continue it first would sit out
// its whole grace period and end in SIGKILL.
func TestAStopReachesAPausedProcess(t *testing.T) {
	h := newHarness(t, one(helperCmd+helperEnv("listen")+`  port: none
`))

	h.start("a")
	h.awaitState("a", 15*time.Second, StateRunning)
	if err := h.eng.Pause("a"); err != nil {
		t.Fatalf("Pause: %v", err)
	}

	ctx, cancel := ctxFor(t, 20*time.Second)
	defer cancel()
	if err := h.eng.StopOne("a"); err != nil {
		t.Fatalf("StopOne: %v", err)
	}
	h.awaitState("a", 15*time.Second, StateStopped)
	if h.state("a").Paused {
		t.Error("the process is still marked paused after being stopped")
	}
	_ = ctx
}

// TestSignalReachesTheProcess: a named signal is delivered to the group, and a
// name that is not a signal is refused rather than guessed at.
func TestSignalReachesTheProcess(t *testing.T) {
	dir := t.TempDir()
	ready, note := filepath.Join(dir, "ready"), filepath.Join(dir, "usr1")
	// The process says when it is ready to be signalled, because a signal that
	// arrives before the trap is installed is a signal that kills it — which is
	// a race in the test, not in the engine.
	h := newHarness(t, one(`
  command: "trap 'touch `+note+`' USR1; touch `+ready+`; while true; do sleep 0.2; done"
  port: none
`))

	h.start("a")
	h.await("the trap to be installed", 15*time.Second, func() bool {
		_, err := os.Stat(ready)
		return err == nil
	})

	if err := h.eng.Signal("a", "SIGUSR1"); err != nil {
		t.Fatalf("Signal: %v", err)
	}
	h.await("the signal to arrive", 10*time.Second, func() bool {
		_, err := os.Stat(note)
		return err == nil
	})

	if err := h.eng.Signal("a", "SIGWAT"); err == nil {
		t.Error("a signal that does not exist was accepted")
	} else if !strings.Contains(err.Error(), "SIGWAT") {
		t.Errorf("error = %v, want it to name the signal", err)
	}
	if err := h.eng.Signal("nosuch", "SIGTERM"); err == nil {
		t.Error("signalling a process that does not exist was accepted")
	}
	h.stop()
}

// stopped reports whether the kernel has the process stopped.
func stopped(pid int) bool {
	out, err := exec.Command("ps", "-o", "state=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return false
	}
	// "T" is stopped, and "T+" for a stopped process in the foreground.
	return strings.HasPrefix(strings.TrimSpace(string(out)), "T")
}

// shorten makes the flap rule testable in seconds rather than in a minute.
func shorten(t *testing.T, threshold int, window time.Duration) {
	t.Helper()
	oldThreshold, oldWindow := flapThreshold, flapWindow
	flapThreshold, flapWindow = threshold, window
	t.Cleanup(func() { flapThreshold, flapWindow = oldThreshold, oldWindow })
}
