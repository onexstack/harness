// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package api

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
)

// sleeper is the process every test here supervises: one that stays up and says
// nothing, which is all the control surface needs to have something to report.
//
// It is one `command` line and not a binary plus args: `command` is handed to a
// shell, so writing the loop here is what makes it a loop. The older spelling —
// `/bin/sh` with `-c ...` in `args` — would nest a shell inside a shell, and the
// inner one would read its "script" out of the outer one's argument list.
const sleeper = `version: 2
processes:
  sleeper:
    command: "while true; do sleep 1; done"
    port: none
`

// newSurface brings up a supervisor over one process and serves its control
// surface on a socket of the test's own.
//
// The socket is not the default one: a test must not take the endpoint a real
// `compose up` would use, and it must not leave a file behind in ~/.harness.
func newSurface(t *testing.T, opts func(*Options)) (*Server, *Client) {
	t.Helper()
	return newSurfaceOver(t, sleeper, opts)
}

// newSurfaceOver is the same over a catalog of the caller's choosing, for the
// tests that need a project with a shape: two processes, a dependency between
// them, a port.
func newSurfaceOver(t *testing.T, catalog string, opts func(*Options)) (*Server, *Client) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, service.CatalogFile), catalog)

	cfg, err := service.Load(service.LoadOptions{
		Repo: dir, HomeDir: dir, WorkDir: dir, Stderr: io.Discard,
	})
	if err != nil {
		t.Fatalf("load the catalog: %v", err)
	}
	eng, err := engine.New(engine.Options{Config: cfg, Namespace: "test"})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := eng.Start(ctx, cfg.Names()); err != nil {
		cancel()
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer stopCancel()
		_ = eng.Stop(stopCtx)
		cancel()
		eng.Close()
	})

	o := Options{Engine: eng, Addr: filepath.Join(shortDir(t), "api.sock"), Stderr: io.Discard}
	if opts != nil {
		opts(&o)
	}
	srv, err := New(o)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv.Start()
	t.Cleanup(func() { _ = srv.Close() })

	if o.Network == "tcp" {
		return srv, DialTCP(srv.Addr(), o.Token)
	}
	return srv, Dial(o.Addr)
}

// shortDir is a directory with a short path, for the socket.
//
// t.TempDir() puts the test's name in the path, and a socket path has a length
// limit that a long test name can exceed — the failure being a bare "invalid
// argument" from bind, which is a confusing way to learn that a name was too
// long. The catalog does not care where it lives, so only the socket moves.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "api")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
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

func TestTheSurfaceReportsWhatTheSupervisorSees(t *testing.T) {
	_, c := newSurface(t, nil)

	procs, err := c.Processes()
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}
	if len(procs) != 1 {
		t.Fatalf("got %d processes, want 1", len(procs))
	}
	if procs[0].Name != "sleeper" || procs[0].State != "Running" || procs[0].PID == 0 {
		t.Errorf("process = %+v, want a running sleeper with a pid", procs[0])
	}

	state, err := c.State()
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if state.Namespace != "test" || len(state.Processes) != 1 {
		t.Errorf("state = %+v, want one process in the test namespace", state)
	}
	if state.At.IsZero() {
		t.Error("the snapshot has no timestamp, so a reader cannot tell how stale it is")
	}
}

// TestStoppingOverTheSurfaceWaitsForTheProcess is the difference between an
// answer and a guess: a caller that read "stopped" has to be looking at a
// stopped process, or every script built on it is wrong the moment it is fast.
func TestStoppingOverTheSurfaceWaitsForTheProcess(t *testing.T) {
	_, c := newSurface(t, nil)

	before, err := c.Processes()
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}

	if err := c.Stop("sleeper"); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	after, err := c.Processes()
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}
	if after[0].State != "Stopped" {
		t.Errorf("state = %q after a stop, want Stopped", after[0].State)
	}
	if after[0].PID != 0 {
		t.Errorf("pid = %d after a stop, want none", after[0].PID)
	}
	if before[0].PID == 0 {
		t.Error("the process had no pid before the stop, so the test proves nothing")
	}
}

func TestRestartingOverTheSurfaceBringsItBack(t *testing.T) {
	_, c := newSurface(t, nil)

	if err := c.Restart("sleeper"); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	// The endpoint answers when the request is accepted, so the wait is here.
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		procs, err := c.Processes()
		if err == nil && procs[0].State == "Running" && procs[0].PID != 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the process did not come back")
}

func TestAskingAboutSomethingUnsupervisedIsNotFound(t *testing.T) {
	_, c := newSurface(t, nil)

	if err := c.Stop("nosuch"); err == nil {
		t.Error("Stop(nosuch) succeeded")
	} else if !contains(err.Error(), "404") {
		t.Errorf("error = %v, want a 404", err)
	}
	if _, err := c.Log("nosuch", 10); err == nil {
		t.Error("Log(nosuch) succeeded")
	}
}

func TestTheLogIsServedFromTheSupervisorsRing(t *testing.T) {
	_, c := newSurface(t, nil)

	lines, err := c.Log("sleeper", 10)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	// The process says nothing, so the answer is an empty list — and it has to
	// be a list rather than null, because a reader that has to handle null is a
	// reader that will get it wrong.
	if lines == nil {
		t.Error("Log returned null rather than an empty list")
	}
}

// TestTheSocketIsPrivate pins the access control: there is no token on a unix
// socket, so the file's mode is the whole of who may drive these services.
func TestTheSocketIsPrivate(t *testing.T) {
	srv, _ := newSurface(t, nil)

	st, err := os.Stat(srv.Addr())
	if err != nil {
		t.Fatalf("stat the socket: %v", err)
	}
	if got := st.Mode().Perm(); got != 0o600 {
		t.Errorf("socket mode = %04o, want 0600", got)
	}
}

// TestCloseTakesTheSocketWithIt: a socket file with nothing behind it is a
// connection refused that looks like a supervisor refusing to answer.
func TestCloseTakesTheSocketWithIt(t *testing.T) {
	srv, _ := newSurface(t, nil)
	path := srv.Addr()

	if err := srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the socket %s is still there after a close", path)
	}
}

func TestTCPRequiresTheToken(t *testing.T) {
	srv, withToken := newSurface(t, func(o *Options) {
		o.Network = "tcp"
		o.Addr = "127.0.0.1:0"
		o.Token = "s3cret"
	})
	if srv.Addr() == "" {
		t.Fatal("the server has no address")
	}

	without := DialTCP(srv.Addr(), "")
	if _, err := without.Processes(); err == nil {
		t.Error("an unauthenticated client was served")
	} else if !contains(err.Error(), "401") {
		t.Errorf("error = %v, want a 401", err)
	}

	if _, err := withToken.Processes(); err != nil {
		t.Errorf("the token was not accepted: %v", err)
	}
	if err := withToken.Stop("sleeper"); err != nil {
		t.Errorf("Stop with a token: %v", err)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
