// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package api

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// dialWS opens one of the streams over the supervisor's own socket.
//
// The URL's host is ignored: the dialer is given the socket, which is the same
// thing the REST client does with a transport. What matters is that the
// handshake goes through the server's door — the upgrade, the authorization, the
// route — rather than through a shortcut.
func dialWS(t *testing.T, srv *Server, path string) *websocket.Conn {
	t.Helper()
	d := websocket.Dialer{
		NetDial: func(_, _ string) (net.Conn, error) {
			return net.Dial("unix", srv.Addr())
		},
	}
	conn, resp, err := d.Dial("ws://supervisor"+path, nil)
	if err != nil {
		status := ""
		if resp != nil {
			status = resp.Status
		}
		t.Fatalf("dial %s: %v (%s)", path, err, status)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// TestTheEventStreamStartsWithTheStateAndThenReportsChanges: the first frame is
// the whole state, so a client that joined late is not one that has to ask
// separately what is true; after that, one change per frame.
func TestTheEventStreamStartsWithTheStateAndThenReportsChanges(t *testing.T) {
	srv, c := newSurface(t, nil)
	conn := dialWS(t, srv, "/v1/events")

	if err := conn.SetReadDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var first wsEvent
	if err := conn.ReadJSON(&first); err != nil {
		t.Fatalf("the first frame: %v", err)
	}
	if len(first.Snapshot) != 1 || first.Snapshot[0].Name != "sleeper" {
		t.Fatalf("the first frame is not the state: %+v", first)
	}
	if first.Snapshot[0].State == "" {
		t.Error("the snapshot has no states in it")
	}

	// Then a change, made through the REST half of the same surface: the two
	// have to be one supervisor's account of one process.
	done := make(chan error, 1)
	go func() { done <- c.Stop("sleeper") }()

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		var ev wsEvent
		if err := conn.ReadJSON(&ev); err != nil {
			t.Fatalf("reading a change: %v", err)
		}
		if ev.Process != "sleeper" {
			continue
		}
		if ev.State == "" {
			// A note rather than a transition, which this stream also carries.
			continue
		}
		if err := <-done; err != nil {
			t.Fatalf("Stop: %v", err)
		}
		return
	}
	t.Fatal("no state change arrived on the stream")
}

// TestTheLogStreamSendsTheTailAndThenWhatArrives: attaching to a service that has
// been talking for an hour must not mean seeing only what it says next.
func TestTheLogStreamSendsTheTailAndThenWhatArrives(t *testing.T) {
	srv, _ := newSurfaceOver(t, `version: 2
processes:
  talker:
    command: "echo first-line; sleep 1; echo second-line; while true; do sleep 1; done"
    port: none
`, nil)

	conn := dialWS(t, srv, "/v1/processes/talker/log/ws?tail=10")
	if err := conn.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}

	seen := []string{}
	for len(seen) < 2 {
		var frame wsLine
		if err := conn.ReadJSON(&frame); err != nil {
			t.Fatalf("after %v: %v", seen, err)
		}
		if frame.Process != "talker" {
			t.Fatalf("a frame for %q arrived on talker's stream", frame.Process)
		}
		seen = append(seen, frame.Line)
	}
	// The first line was written before anybody attached, so it can only be
	// there if the tail was sent.
	if !strings.Contains(strings.Join(seen, "\n"), "first-line") {
		t.Errorf("the stream began with %v, want the lines already held", seen)
	}
	if !strings.Contains(strings.Join(seen, "\n"), "second-line") {
		t.Errorf("the stream did not continue with what arrived: %v", seen)
	}
}

// TestAStreamRefusesWhatItCannotServe: a bad tail and an unknown process are
// answered before the upgrade, so a client gets a status rather than a socket
// that opens and immediately says something strange.
func TestAStreamRefusesWhatItCannotServe(t *testing.T) {
	srv, _ := newSurface(t, nil)

	d := websocket.Dialer{NetDial: func(_, _ string) (net.Conn, error) {
		return net.Dial("unix", srv.Addr())
	}}
	if _, resp, err := d.Dial("ws://supervisor/v1/processes/nosuch/log/ws", nil); err == nil {
		t.Error("a stream for a process that is not supervised was accepted")
	} else if resp == nil || resp.StatusCode != 404 {
		t.Errorf("status = %v, want 404", resp)
	}
	if _, resp, err := d.Dial("ws://supervisor/v1/processes/sleeper/log/ws?tail=x", nil); err == nil {
		t.Error("a tail that is not a count was accepted")
	} else if resp == nil || resp.StatusCode != 400 {
		t.Errorf("status = %v, want 400", resp)
	}
}
