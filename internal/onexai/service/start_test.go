// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package service

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// startRuntime is a Runtime with nothing but a catalog, for the questions that
// are about the order rather than about the processes.
func startRuntime(cfg *Config) *Runtime {
	return NewRuntime(Options{
		Config: cfg, Out: io.Discard, ErrOut: io.Discard, Namespace: "test",
	})
}

func TestStartOrdersDependenciesFirst(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  web:
    depends_on:
      db: {condition: process_healthy}
  db:
`, "")

	order, graph := startRuntime(cfg).startOrder(cfg.Names())
	if graph == nil {
		t.Fatal("no dependency graph was built")
	}
	if want := []string{"db", "web"}; !equalStrings(order, want) {
		t.Errorf("start order = %v, want %v", order, want)
	}
}

// TestStartKeepsItsOldOrderWhenNothingDependsOnAnything is the property that
// keeps this from being a behaviour change: the graph is built over the order
// the command has always used, so a catalog that declares no dependencies
// starts in exactly the order it did before dependencies existed.
func TestStartKeepsItsOldOrderWhenNothingDependsOnAnything(t *testing.T) {
	// Declared with jobserver first, which is the position StartNames moves it
	// out of.
	cfg, _ := loadTest(t, `version: 2
processes:
  jobserver:
  iam:
  agent:
`, "")

	order, _ := startRuntime(cfg).startOrder(cfg.Names())
	if want := []string{"iam", "agent", "jobserver"}; !equalStrings(order, want) {
		t.Errorf("start order = %v, want %v", order, want)
	}
}

// TestStartRefusesAConditionItCannotHonour: `compose start` launches and returns, so
// a process it started is one it cannot observe the end of. Treating "wait for
// it to finish" as satisfied would let a migration look like it had run, so it
// is refused and the message says what can do it.
func TestStartRefusesAConditionItCannotHonour(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  migrate:
  web:
    depends_on:
      migrate: {condition: process_completed_successfully}
`, "")

	rt := startRuntime(cfg)
	_, graph := rt.startOrder(cfg.Names())
	rep, blocked := rt.dependencyBlocked("web", graph)
	if !blocked {
		t.Fatal("a condition that cannot be honoured was accepted")
	}
	for _, want := range []string{"migrate", "finish", "harness compose up"} {
		if !strings.Contains(rep.result.Detail, want) {
			t.Errorf("detail = %q, want it to mention %q", rep.result.Detail, want)
		}
	}
	if rep.result.Cause != CauseDependency {
		t.Errorf("cause = %q, want %q", rep.result.Cause, CauseDependency)
	}
	if rep.result.Summary != StateSkipped {
		t.Errorf("summary = %q, want %q", rep.result.Summary, StateSkipped)
	}
}

// neverReadyConfig builds a catalog whose one service starts, never listens, and
// says its pid on the way — the shape of a start that fails at the readiness
// gate rather than at the fork.
func neverReadyConfig(t *testing.T, name string) (*Config, string) {
	t.Helper()
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	cfgDir := filepath.Join(dir, "configs")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}

	pidFile := filepath.Join(dir, "pid")
	script := "#!/bin/sh\necho $$ > " + pidFile + "\nsleep 300\n"
	if err := os.WriteFile(filepath.Join(binDir, "fake"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	// A port nothing will ever listen on: the config names it, so the port
	// resolves, and the readiness probe is what fails.
	port := freePort(t)
	body := "listen: 127.0.0.1:" + strconv.Itoa(port) + "\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "fake.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{
		BinDir:    binDir,
		ConfigDir: cfgDir,
		LogDir:    filepath.Join(dir, "logs"),
		Timeouts:  Timeouts{Term: 1, Kill: 1, Health: 1},
		Processes: map[string]*Process{name: {
			Bin:  "fake",
			Port: "listen",
			ReadinessProbe: &Probe{
				TCP:              &TCPProbe{Port: port},
				PeriodSeconds:    1,
				TimeoutSeconds:   1,
				SuccessThreshold: 1,
				FailureThreshold: 1,
			},
		}},
		order:  []string{name},
		stderr: io.Discard,
	}
	return cfg, pidFile
}

// TestAStartThatNeverBecomesReadyDoesNotLeaveTheProcessBehind is the difference
// between a failed start and a second, more confusing one: a process left up but
// not serving holds its port, so the next start collides with it and a list
// reports it as something nobody manages.
func TestAStartThatNeverBecomesReadyDoesNotLeaveTheProcessBehind(t *testing.T) {
	const name = "fake"
	cfg, pidFile := neverReadyConfig(t, name)

	var errOut strings.Builder
	rt := NewRuntime(Options{
		Config: cfg, Out: io.Discard, ErrOut: &errOut, Namespace: "test",
	})

	results := rt.Start(context.Background(), []string{name})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if !results[0].Failed {
		t.Fatalf("the start reported success: %+v", results[0])
	}

	pid := readPID(t, pidFile)
	if pid == 0 {
		t.Fatalf("the service never started; stderr:\n%s", errOut.String())
	}
	// The process group is what has to be gone, not just the process: a service
	// killed on its own leaves whatever it forked running.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && GroupAlive(pid) {
		time.Sleep(50 * time.Millisecond)
	}
	if GroupAlive(pid) {
		t.Errorf("pid %d was left running after a failed start", pid)
	}
	// And the failure is recorded, so a later `stop` knows about the lease a
	// forced kill may have left held.
	if !strings.Contains(errOut.String(), "last 30 lines") {
		t.Errorf("the log tail was not shown:\n%s", errOut.String())
	}
}

// readPID reads the pid the fixture script wrote.
func readPID(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(path)
		if err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				return n
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	return 0
}
