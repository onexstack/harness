// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// twoProcesses is a project with a shape: a database nobody listens on, and an
// api that waits for it. It is what the graph, the project summary and the
// dependency-aware edges are about.
const twoProcesses = `version: 2
processes:
  db:
    command: "while true; do sleep 1; done"
    port: none
  api:
    command: "while true; do sleep 1; done"
    port: none
    depends_on:
      db: {condition: process_started}
`

func TestTheProjectSaysWhatItIsRunning(t *testing.T) {
	_, c := newSurfaceOver(t, twoProcesses, nil)

	p, err := c.Project()
	if err != nil {
		t.Fatalf("Project: %v", err)
	}
	if p.Processes != 2 || p.Running != 2 {
		t.Errorf("project says %d processes, %d running, want 2 and 2", p.Processes, p.Running)
	}
	if p.Namespace == "" || p.Repo == "" {
		t.Errorf("the project does not say which checkout it is: %+v", p)
	}
	if p.Version == 0 {
		t.Error("the project does not say which catalog schema it reads")
	}
	if p.StartedAt.IsZero() || p.Uptime == "" {
		t.Errorf("the project does not say since when: %+v", p)
	}
	if p.Paused != 0 {
		t.Errorf("paused = %d before anything was paused", p.Paused)
	}
}

func TestTheGraphSaysWhatWaitsForWhat(t *testing.T) {
	_, c := newSurfaceOver(t, twoProcesses, nil)

	g, err := c.Graph()
	if err != nil {
		t.Fatalf("Graph: %v", err)
	}
	names := map[string]bool{}
	for _, n := range g.Nodes {
		names[n.Name] = true
		if n.State == "" {
			t.Errorf("%s has no state", n.Name)
		}
	}
	if !names["db"] || !names["api"] {
		t.Fatalf("the graph holds %v, want both processes", names)
	}

	// One edge, in the direction the wait goes: db is waited for, api waits.
	if len(g.Edges) != 1 {
		t.Fatalf("got %d edges, want 1: %+v", len(g.Edges), g.Edges)
	}
	e := g.Edges[0]
	if e.From != "db" || e.To != "api" {
		t.Errorf("edge is %s → %s, want db → api", e.From, e.To)
	}
	if e.Condition == "" {
		t.Error("the edge does not say what it is waiting for")
	}
}

func TestGroupsAreTheCatalogsLabels(t *testing.T) {
	_, c := newSurfaceOver(t, `version: 2
processes:
  db:
    command: "while true; do sleep 1; done"
    port: none
    group: [core, data]
`, nil)

	raw, err := c.Raw("GET", "/v1/groups", "")
	if err != nil {
		t.Fatalf("GET /v1/groups: %v", err)
	}
	for _, want := range []string{"core", "data"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the group list does not mention %q: %s", want, raw)
		}
	}
}

// TestPortsComeFromTheMachineAndNotTheCatalog: the two answers can disagree, and
// the endpoint reports both rather than picking one. A process that is listening
// on nothing is an empty list, not an error.
func TestPortsComeFromTheMachineAndNotTheCatalog(t *testing.T) {
	_, c := newSurface(t, nil)

	ports, err := c.Ports("sleeper")
	if err != nil {
		t.Fatalf("Ports: %v", err)
	}
	if len(ports.Ports) != 0 {
		t.Errorf("sleeper listens on %v, want nothing", ports.Ports)
	}
	if ports.PID == 0 {
		t.Error("the report does not say which process was asked")
	}

	if _, err := c.Ports("nosuch"); err == nil {
		t.Error("asking about a process that is not supervised was accepted")
	}
}

// TestPauseOverTheSurface: the flag the state carries, and the state the kernel
// is in, in one test — because either alone can be true while the other is not.
func TestPauseOverTheSurface(t *testing.T) {
	_, c := newSurface(t, nil)

	before, err := c.Processes()
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}
	pid := before[0].PID

	if err := c.Pause("sleeper"); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	paused, err := c.Processes()
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}
	if !paused[0].Paused {
		t.Error("the supervisor does not report the process as paused")
	}
	if paused[0].PID != pid {
		t.Errorf("the pid changed across a pause: %d → %d", pid, paused[0].PID)
	}

	if err := c.Unpause("sleeper"); err != nil {
		t.Fatalf("Unpause: %v", err)
	}
	after, err := c.Processes()
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}
	if after[0].Paused {
		t.Error("the supervisor still reports the process as paused")
	}
	if after[0].PID != pid {
		t.Errorf("the pid changed across an unpause: %d → %d", pid, after[0].PID)
	}

	// A process that is not here is a 404 and not a 500: the answer is about the
	// name, not about the machine.
	if err := c.Pause("nosuch"); err == nil {
		t.Error("pausing a process that is not supervised was accepted")
	}
}

// TestSignalOverTheSurface: the signal really arrives, and a name that is not a
// signal is refused rather than answered with something else.
func TestSignalOverTheSurface(t *testing.T) {
	dir := t.TempDir()
	ready, note := filepath.Join(dir, "ready"), filepath.Join(dir, "usr1")
	catalog := `version: 2
processes:
  sleeper:
    command: "trap 'touch ` + note + `' USR1; touch ` + ready + `; while true; do sleep 1; done"
    port: none
`
	_, c := newSurfaceOver(t, catalog, nil)

	await(t, "the trap to be installed", func() bool {
		_, err := os.Stat(ready)
		return err == nil
	})
	if err := c.Signal("sleeper", "SIGUSR1"); err != nil {
		t.Fatalf("Signal: %v", err)
	}
	await(t, "the signal to arrive", func() bool {
		_, err := os.Stat(note)
		return err == nil
	})

	if err := c.Signal("sleeper", "SIGWAT"); err == nil {
		t.Error("a signal that does not exist was accepted")
	} else if !strings.Contains(err.Error(), "SIGWAT") {
		t.Errorf("error = %v, want it to name the signal", err)
	}
	if err := c.Signal("nosuch", "SIGUSR1"); err == nil {
		t.Error("signalling a process that is not supervised was accepted")
	}
}

// TestForgettingTheLogLeavesTheFile: the supervisor's copy goes, the record
// stays. A client that clears the pane has not destroyed the evidence.
func TestForgettingTheLogLeavesTheFile(t *testing.T) {
	srv, c := newSurfaceOver(t, `version: 2
processes:
  talker:
    command: "echo something-to-remember; while true; do sleep 1; done"
    port: none
`, nil)

	await(t, "the line to be read", func() bool {
		lines, err := c.Log("talker", 10)
		return err == nil && len(lines) > 0
	})

	if err := c.ForgetLog("talker"); err != nil {
		t.Fatalf("ForgetLog: %v", err)
	}
	lines, err := c.Log("talker", 10)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	if len(lines) != 0 {
		t.Errorf("the supervisor still holds %d lines: %v", len(lines), lines)
	}
	// The file is where the line still is, which is the point of the endpoint
	// being about memory rather than about the record.
	path := srv.eng.Config().LogPath(srv.eng.Namespace(), "talker")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !strings.Contains(string(body), "something-to-remember") {
		t.Errorf("the file was truncated too: %s", body)
	}
}

// await waits for a condition over the API, which is always a matter of time:
// the supervisor acts on its own tick, and a test that read the state once would
// be testing the tick's length.
func await(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("waited 15s for %s", what)
}
