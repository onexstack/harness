// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// ctxFor bounds a harness call, so a stuck engine fails the test rather than
// hanging the run.
func ctxFor(t *testing.T, d time.Duration) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.Background(), d)
}

// TestHelperProcess is the process under supervision. It is not a test of
// anything: it is what the engine starts, because a supervisor's whole job is
// to react to what a process does and the only honest way to check that is to
// run one that does it.
//
// It is the same test binary, re-executed with -test.run pointing at this
// function, which is how the package's other process tests work too. The
// behaviour comes from HARNESS_HELPER_MODE, so one binary can be a process that
// exits immediately, one that refuses to die, and one that holds a port.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv("HARNESS_HELPER_MODE")
	if mode == "" {
		t.Skip("not a helper invocation")
	}
	recordSpawn()

	switch {
	case strings.HasPrefix(mode, "exit:"):
		os.Exit(atoi(trim(mode, "exit:")))
	case strings.HasPrefix(mode, "sleep-exit:"):
		// sleep-exit:<seconds>:<code>
		parts := strings.Split(trim(mode, "sleep-exit:"), ":")
		time.Sleep(time.Duration(atoi(parts[0])) * time.Second)
		os.Exit(atoi(parts[1]))
	case strings.HasPrefix(mode, "log:"):
		// A line, then keep running: the line is for a ready_log_line.
		fmt.Println(trim(mode, "log:"))
		runForever(false)
	case mode == "line-exit":
		// A line, then an exit: the shape of a service that reports something
		// on its way down, which is what a restart has to leave in the log.
		fmt.Println(os.Getenv("HARNESS_HELPER_SAY"))
		os.Exit(atoi(os.Getenv("HARNESS_HELPER_CODE")))
	case mode == "ignore-sigterm":
		runForever(true)
	case strings.HasPrefix(mode, "trap-term:"):
		// Record that a signal arrived, and refuse to die from it. It is how a
		// test tells "asked to stop" apart from "stopped some other way" —
		// which is the whole question a configured shutdown command raises.
		note := trim(mode, "trap-term:")
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGTERM)
		go func() {
			for range ch {
				_ = os.WriteFile(note, []byte("term\n"), 0o644)
			}
		}()
		runForever(false)
	case strings.HasPrefix(mode, "stop-on:"):
		// Exit when a file appears. It is how a test makes a service that
		// actually stops when its shutdown command runs.
		note := trim(mode, "stop-on:")
		for {
			if _, err := os.Stat(note); err == nil {
				os.Exit(0)
			}
			time.Sleep(50 * time.Millisecond)
		}
	case mode == "listen":
		// Deliberately nothing: a process that never listens, for a readiness
		// probe that is supposed to fail.
		runForever(false)
	default:
		runForever(false)
	}
	os.Exit(0)
}

// runForever blocks until the process is killed. When trap is set, SIGTERM is
// caught and ignored so that only SIGKILL ends it.
func runForever(trap bool) {
	if trap {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGTERM)
		go func() {
			for range ch {
			}
		}()
	}
	for {
		time.Sleep(time.Hour)
	}
}

// recordSpawn appends a line to the file HARNESS_HELPER_COUNT_FILE names, so a
// test can count how many times a process was started. A count is the only way
// to prove a negative: that something was *not* relaunched.
//
// It also says what it found on stdout, which is the process's own log — the
// one place a reader can see this from, since a helper that fails to record
// itself is a helper whose absence looks exactly like never being started.
func recordSpawn() {
	path := os.Getenv("HARNESS_HELPER_COUNT_FILE")
	fmt.Printf("helper started: mode=%q count_file=%q\n", os.Getenv("HARNESS_HELPER_MODE"), path)
	if path == "" {
		fmt.Println("helper: no count file to record itself in")
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Printf("helper: cannot record itself: %v\n", err)
		return
	}
	defer f.Close()
	fmt.Fprintln(f, "spawn")
}

func trim(s, prefix string) string { return strings.TrimPrefix(s, prefix) }

func atoi(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}

// ---------------------------------------------------------------------------
// harness

// harness is one engine over one temporary checkout.
type harness struct {
	t   *testing.T
	dir string
	cfg *service.Config
	sto *store.CheckoutStore
	eng *Engine
}

// newHarness builds an engine over a catalog written from a body of processes.
//
// The body is YAML for the `processes:` map. Every entry is given the test
// binary as its command, because the thing a supervisor starts here has to be
// something this test can make behave.
// newHarness is newHarnessWith and nothing else, which is what most tests want.
func newHarness(t *testing.T, processes string) *harness {
	t.Helper()
	return newHarnessWith(t, processes, nil)
}

// newHarnessWith builds an engine over a catalog and lets a test adjust the
// options — for the ones that need to inject something the harness cannot
// invent, like a lease a previous forced stop left behind.
func newHarnessWith(t *testing.T, processes string, adjust func(*Options)) *harness {
	t.Helper()
	return newHarnessProject(t, "", processes, adjust)
}

// newHarnessProject is newHarnessWith for a test that needs a project-level key
// — `env_cmds`, `environment`, a shell — and not only a list of processes.
// project is YAML at the top level of the catalog.
func newHarnessProject(t *testing.T, project, processes string, adjust func(*Options)) *harness {
	t.Helper()
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("locate the test binary: %v", err)
	}

	body := "version: 2\n" + project + "processes:\n" + indentAll(processes, "  ")
	body = strings.ReplaceAll(body, "{self}", self)
	body = strings.ReplaceAll(body, "{count}", filepath.Join(dir, "spawns"))
	body = strings.ReplaceAll(body, "{dir}", dir)
	writeFile(t, filepath.Join(dir, service.CatalogFile), body)

	cfg, err := service.Load(service.LoadOptions{
		Repo: dir, HomeDir: dir, WorkDir: dir, Stderr: io.Discard,
	})
	if err != nil {
		t.Fatalf("load the catalog:\n%s\n%v", body, err)
	}

	st, err := store.Open(filepath.Join(dir, "harness.db"))
	if err != nil {
		t.Fatalf("open the store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	scoped := st.ForCheckout(dir)
	opts := Options{Config: cfg, Store: scoped, Namespace: "test"}
	if adjust != nil {
		adjust(&opts)
	}
	eng, err := New(opts)
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	t.Cleanup(eng.Close)

	// A process test that fails almost always fails somewhere a reader cannot
	// see: what the machine was actually told to run, and what the process said
	// on its way. Both are dumped rather than left to be reconstructed.
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		t.Logf("catalog:\n%s", body)
		for _, s := range eng.Snapshot() {
			bin, argv := cfg.LaunchArgs(s.Name)
			b, _ := os.ReadFile(cfg.LogPath("test", s.Name))
			t.Logf("%s: %s — %s\n  exec: %s %v\n  log:\n%s",
				s.Name, s.State, s.Detail, bin, argv, b)
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			t.Logf("  dir: %s", e.Name())
		}
	})

	return &harness{t: t, dir: dir, cfg: cfg, sto: scoped, eng: eng}
}

// spawns is how many times the helper has been started.
func (h *harness) spawns() int {
	b, err := os.ReadFile(filepath.Join(h.dir, "spawns"))
	if err != nil {
		return 0
	}
	return strings.Count(strings.TrimSpace(string(b)), "spawn")
}

// state is one process's state, or an empty one when it is not there.
func (h *harness) state(name string) ProcessState {
	for _, s := range h.eng.Snapshot() {
		if s.Name == name {
			return s
		}
	}
	return ProcessState{}
}

// awaitState waits for a process to be in one of the given states.
//
// It waits rather than asserts because everything this engine does happens on a
// tick: a test that read the state immediately after causing a change would be
// testing the tick's length instead of the machine.
func (h *harness) awaitState(name string, within time.Duration, states ...State) ProcessState {
	h.t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		s := h.state(name)
		for _, want := range states {
			if s.State == want {
				return s
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	s := h.state(name)
	h.t.Fatalf("%s stayed in %s (%s) for %s, want one of %v",
		name, s.State, s.Detail, within, states)
	return s
}

// logContents is a process's log file.
func (h *harness) logContents(name string) string {
	b, err := os.ReadFile(h.cfg.LogPath("test", name))
	if err != nil {
		return ""
	}
	return string(b)
}

// await waits for a condition to hold.
//
// # Why nothing about a process may be asserted immediately
//
// Running means the process was started, not that it has done anything: the
// engine says so the moment the fork succeeds, and what the process then writes
// arrives some microseconds or milliseconds later. A test that read its output
// on the next line would be racing the process it just started, and would fail
// or pass depending on the machine.
func (h *harness) await(what string, within time.Duration, cond func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatalf("waited %s for %s", within, what)
}

// awaitSpawns waits for at least n starts.
func (h *harness) awaitSpawns(n int, within time.Duration) {
	h.t.Helper()
	h.await(fmt.Sprintf("%d spawns (have %d)", n, h.spawns()), within, func() bool {
		return h.spawns() >= n
	})
}

// awaitLog waits for a process's log to contain something.
func (h *harness) awaitLog(name, needle string, within time.Duration) {
	h.t.Helper()
	h.await(fmt.Sprintf("%q in %s's log", needle, name), within, func() bool {
		return strings.Contains(h.logContents(name), needle)
	})
}

// start brings the selection up and returns once it has settled.
func (h *harness) start(sel ...string) {
	h.t.Helper()
	ctx, cancel := ctxFor(h.t, 30*time.Second)
	defer cancel()
	if err := h.eng.Start(ctx, sel); err != nil {
		h.t.Fatalf("start: %v", err)
	}
}

// stop takes everything down.
func (h *harness) stop() {
	h.t.Helper()
	ctx, cancel := ctxFor(h.t, 30*time.Second)
	defer cancel()
	if err := h.eng.Stop(ctx); err != nil {
		h.t.Fatalf("stop: %v", err)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func indentAll(s, prefix string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "\n") + "\n"
}
