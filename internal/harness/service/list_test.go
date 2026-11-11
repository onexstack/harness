// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package service

import (
	"io"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// configWithNoReadablePort is a catalog whose one service has a built-in port
// and no config file to read a real one out of.
func configWithNoReadablePort(t *testing.T, name string, builtin int) *Config {
	t.Helper()
	dir := t.TempDir()
	return &Config{
		BinDir:    filepath.Join(dir, "bin"),
		ConfigDir: filepath.Join(dir, "nowhere"),
		LogDir:    filepath.Join(dir, "logs"),
		Processes: map[string]*Process{name: {Bin: "fake", Port: "listen", PortFallback: builtin}},
		order:     []string{name},
		stderr:    io.Discard,
	}
}

// TestAPortThatIsNotTheServicesIsNotAttributedToIt: the built-in number says
// nothing about where a service listens, so asking who holds it would name
// whatever process happens to be there as this service's — a stranger reported
// under our name, which is the one thing the STATE column must not do.
func TestAPortThatIsNotTheServicesIsNotAttributedToIt(t *testing.T) {
	// Something else is listening, on the number the built-in table would guess.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot bind a loopback listener: %v", err)
	}
	defer func() { _ = l.Close() }()
	_, portStr, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	occupied, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	cfg := configWithNoReadablePort(t, "agent", occupied)
	if !PortInUse(occupied) {
		t.Fatalf("the listener on %d is not visible to PortInUse, so this test proves nothing", occupied)
	}

	r := NewRuntime(Options{Config: cfg, Out: io.Discard, ErrOut: io.Discard})
	got := r.List([]string{"agent"})
	if len(got) != 1 {
		t.Fatalf("List returned %d results", len(got))
	}
	res := got[0]

	if res.Summary != StateNoPort {
		t.Errorf("state = %q, want %q", res.Summary, StateNoPort)
	}
	if res.PortSource != PortSourceDefault {
		t.Errorf("port_source = %q, want %q", res.PortSource, PortSourceDefault)
	}
	// The number stays: it is what a start or stop would use.
	if res.Port != occupied {
		t.Errorf("port = %d, want the built-in %d", res.Port, occupied)
	}
	if res.PortS != PortUnknown {
		t.Errorf("port_state = %q; a port this service was never configured for is not ours to describe", res.PortS)
	}
	if res.PID != 0 {
		t.Errorf("a stranger's pid %d was reported under this service", res.PID)
	}
	if !strings.Contains(res.Detail, "listen") || !strings.Contains(res.Detail, "built-in default") {
		t.Errorf("DETAIL does not say what is missing and what the number is: %q", res.Detail)
	}
}
