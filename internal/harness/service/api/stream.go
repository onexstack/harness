// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
)

// The two streams, and why they are here at all.
//
// Everything else on this surface is a question with an answer. These two are
// the supervisor being watched while it works: a client that wants to draw what
// is happening — a console, another checkout's tooling, a test — has no way to
// ask "and then what", and polling the state once a second is a client deciding
// what it missed.
//
// The supervisor's own output is not this. `compose up` prints to a terminal and
// `--no-tui` prints lines to a pipe, and both are a person reading. This is the
// same information for a program that intends to act on it.

// wsUpgrader allows any origin, deliberately.
//
// The endpoint is a unix socket with mode 0600 or a TCP listener that was given
// a token. An Origin check is for a browser talking to a service on the same
// origin; here there is no origin to check — the socket's file mode is the
// access control, and a check that guessed at hosts would refuse the callers
// this exists for.
var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4 << 10,
	WriteBufferSize: 16 << 10,
	// A client is expected to send nothing; anything it does send is read and
	// dropped, because reading is also how this notices it has gone away.
	CheckOrigin: func(*http.Request) bool { return true },
}

// wsEvent is one frame of the event stream.
//
// One struct with an optional snapshot rather than a tagged union: a client
// reads a frame, and what it finds in it says what happened. The alternative —
// a type field and four shapes — is a decoder on the client for a difference
// this shape already carries.
type wsEvent struct {
	// Snapshot is sent once, first: a client that joined a minute ago and one
	// that joined now must not have to ask separately what the state is.
	Snapshot []Process `json:"snapshot,omitempty"`
	// Process is the subject of a change, empty for anything about the project.
	Process string `json:"process,omitempty"`
	// State is a transition's destination; Ready, Paused and Restarts travel
	// with it because they change without the state changing.
	State    string `json:"state,omitempty"`
	Ready    bool   `json:"ready,omitempty"`
	Paused   bool   `json:"paused,omitempty"`
	Restarts int    `json:"restarts,omitempty"`
	// Detail is what the state cannot carry: why it is restarting, what it is
	// waiting for.
	Detail string `json:"detail,omitempty"`
	// Note is the supervisor saying something that is not a state: a watch it
	// gave up on, a lease it waited out.
	Note string `json:"note,omitempty"`
	// At is when the supervisor sent it, which is not when the client read it.
	At time.Time `json:"at"`
}

// wsLine is one frame of the log stream. It is the same pair the /log endpoint
// returns, one at a time.
type wsLine struct {
	Process string `json:"process"`
	Line    string `json:"line"`
	// Truncated marks the frame that says the supervisor forgot what it held, so
	// that a pane showing the log can clear itself rather than keep lines that
	// are gone.
	Truncated bool      `json:"truncated,omitempty"`
	At        time.Time `json:"at"`
}

// events is the state stream: the snapshot, then every change.
//
// Log lines are deliberately not here. They arrive by the thousand and a client
// that wants them wants only them — /v1/processes/{name}/log/ws is that stream,
// and mixing the two would make every reader of the state filter the noise out.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		// Upgrade has already answered: it writes the response itself when it
		// refuses, and answering twice confuses the client rather than the
		// server.
		return
	}
	defer conn.Close()

	// Subscribed before the snapshot is taken, so that a change happening while
	// the snapshot is being marshalled is in the queue rather than missing.
	sub := s.eng.Subscribe(1024)
	defer sub.Close()

	if err := conn.WriteJSON(wsEvent{
		Snapshot: s.processesOf(),
		At:       time.Now(),
	}); err != nil {
		return
	}

	gone := watchForClose(conn)
	for {
		select {
		case <-gone:
			return
		case <-r.Context().Done():
			return
		case ev := <-sub.C:
			out := wsEvent{
				Process:  ev.Process,
				Ready:    ev.Ready,
				Restarts: ev.Restarts,
				Detail:   ev.Detail,
				At:       ev.At,
			}
			switch ev.Kind {
			case engine.EventState:
				out.State = string(ev.To)
			case engine.EventNote:
				out.Note = ev.Detail
			default:
				// A log line, which this stream does not carry.
				continue
			}
			if err := conn.WriteJSON(out); err != nil {
				return
			}
		}
	}
}

// logStream is one process's output, as it arrives.
func (s *Server) logStream(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := s.one(name); !ok {
		httpError(w, http.StatusNotFound, fmt.Errorf("%s is not supervised here", name))
		return
	}
	// Validated before the upgrade, so that a bad tail is a 400 with a body
	// rather than a socket that opens and immediately says something strange.
	tail := 50
	if v := r.URL.Query().Get("tail"); v != "" {
		n, cerr := strconv.Atoi(v)
		if cerr != nil || n < 0 {
			httpError(w, http.StatusBadRequest, fmt.Errorf("tail=%q is not a count", v))
			return
		}
		tail = n
	}

	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	for _, line := range s.eng.Lines(name, tail) {
		if err := conn.WriteJSON(wsLine{Process: name, Line: line, At: time.Now()}); err != nil {
			return
		}
	}

	sub := s.eng.Subscribe(1024)
	defer sub.Close()

	gone := watchForClose(conn)
	for {
		select {
		case <-gone:
			return
		case <-r.Context().Done():
			return
		case ev := <-sub.C:
			if ev.Kind != engine.EventLog || ev.Process != name {
				continue
			}
			if err := conn.WriteJSON(wsLine{
				Process: ev.Process, Line: ev.Line, Truncated: ev.Truncated, At: ev.At,
			}); err != nil {
				return
			}
		}
	}
}

// watchForClose reads from a connection nothing is expected to say, and reports
// that it has gone when reading fails.
//
// It is how a client that walks away is noticed: writing to a closed socket
// eventually fails, but only once a frame is written, and a quiet project can be
// quiet for hours. Reading closes the loop the moment the client is gone.
func watchForClose(conn *websocket.Conn) <-chan struct{} {
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		// Any error, including the ordinary close: there is nobody left to talk
		// to either way, and the stream has nothing to say to an empty room.
		_, _, _ = conn.ReadMessage()
	}()
	return gone
}
