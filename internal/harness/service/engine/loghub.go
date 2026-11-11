// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"bytes"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"

	"code.feizaonet.com/ai/harness/internal/harness/service"
)

// logHub keeps the recent output of every process, and passes each new line on.
//
// # The file is the source, and this is a cache of it
//
// Output is not taken from a pipe the supervisor holds. A pipe would mean the
// supervisor owns the write end, so a supervisor that died would kill every
// service with SIGPIPE — an unthinkable failure mode for the thing whose job is
// to keep them alive. Instead each process writes to its own file, exactly as
// `compose start` leaves it, and this reads that file. The cost is one poll
// interval of latency, which a terminal cannot show anyone anyway.
//
// The rings exist so that something joining late — a TUI, an HTTP client
// asking for recent logs, a readiness condition looking for a line — can see
// what already happened without re-reading a file that may be large.
type logHub struct {
	max int
	pub func(Event)

	mu    sync.Mutex
	rings map[string]*ring
	// last is when each process last said anything, which is the only way to
	// answer "is this one still working or merely still running". A service that
	// is hung and one that is thinking look identical in every other field.
	last map[string]time.Time
}

func newLogHub(max int, pub func(Event)) *logHub {
	if max <= 0 {
		max = service.DefaultLogLength
	}
	return &logHub{max: max, pub: pub, rings: map[string]*ring{}, last: map[string]time.Time{}}
}

// writer returns the sink to follow a process's log file with.
//
// plain asks for the escape sequences the process writes to be taken out before
// anything in memory sees them. It is a process's own choice and not the hub's,
// so it is a property of the writer: two processes writing to the same board
// may disagree about whether their output is legible raw.
func (h *logHub) writer(name string, plain bool) *logWriter {
	return &logWriter{hub: h, name: name, plain: plain}
}

// silentFor is how long a process has been saying nothing, and whether it has
// ever said anything at all.
//
// A process that has been running for an hour without a line and one that
// started a second ago are different answers to "is this thing working", and a
// board that showed the same thing for both would be showing nothing.
func (h *logHub) silentFor(name string, now time.Time) (time.Duration, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	at, ok := h.last[name]
	if !ok {
		return 0, false
	}
	return now.Sub(at), true
}

// truncate empties what the hub remembers of a process. The file on disk is not
// touched — see Process.TruncateLog for why that is the deliberate reading of
// the name.
//
// A truncation is published like any other change, so that something reading the
// rings rather than polling them can tell "nothing new" from "everything went
// away".
func (h *logHub) truncate(name string) {
	h.mu.Lock()
	if r := h.rings[name]; r != nil {
		r.lines = nil
	}
	h.mu.Unlock()

	h.pub(Event{Kind: EventLog, Process: name, Line: "", Truncated: true})
}

// lines returns up to the last tail lines of a process's output. A tail of zero
// or less returns everything the ring holds.
func (h *logHub) lines(name string, tail int) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rings[name]
	if r == nil {
		return nil
	}
	return r.tail(tail)
}

// contains reports whether a process's recent output has a line with needle in
// it, which is what a `ready_log_line` asks.
func (h *logHub) contains(name, needle string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rings[name]
	if r == nil {
		return false
	}
	for _, line := range r.lines {
		if strings.Contains(line, needle) {
			return true
		}
	}
	return false
}

// append records one line and publishes it.
func (h *logHub) append(name, line string) {
	h.mu.Lock()
	r := h.rings[name]
	if r == nil {
		r = &ring{max: h.max}
		h.rings[name] = r
	}
	r.add(line)
	h.last[name] = time.Now()
	h.mu.Unlock()

	h.pub(Event{Kind: EventLog, Process: name, Line: line})
}

// ring is a bounded list of lines.
type ring struct {
	lines []string
	max   int
}

func (r *ring) add(line string) {
	r.lines = append(r.lines, line)
	if len(r.lines) > r.max {
		// Copied rather than resliced: a reslice keeps the whole backing array
		// alive, which for a long-running process is every line it ever wrote.
		r.lines = append([]string(nil), r.lines[len(r.lines)-r.max:]...)
	}
}

func (r *ring) tail(n int) []string {
	if n <= 0 || n > len(r.lines) {
		n = len(r.lines)
	}
	return append([]string(nil), r.lines[len(r.lines)-n:]...)
}

// logWriter turns a byte stream into whole lines.
//
// A line cannot be published before it is finished: a chunk boundary lands
// wherever the kernel happened to put it, so what follows the last newline is
// held back until the newline arrives. The buffer is therefore bounded by the
// longest line a process writes, not by the stream.
type logWriter struct {
	hub  *logHub
	name string
	// plain strips escape sequences before the line is recorded. See
	// logHub.writer and Process.DisableAnsiColors.
	plain bool

	mu  sync.Mutex
	buf []byte
}

func (w *logWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.buf = append(w.buf, b...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(b), nil
		}
		line := strings.TrimRight(string(w.buf[:i]), "\r")
		w.buf = w.buf[i+1:]
		if line != "" {
			w.hub.append(w.name, w.render(line))
		}
	}
}

// flush publishes a line the stream ended without a newline after. Followers
// call it when they stop, so a process that was killed mid-line still has its
// last words recorded.
func (w *logWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) == 0 {
		return
	}
	line := strings.TrimRight(string(w.buf), "\r\n")
	w.buf = nil
	if line != "" {
		w.hub.append(w.name, w.render(line))
	}
}

// render is the line as it should be remembered. Stripping happens here, at the
// one place every line passes through, rather than wherever it is displayed: the
// board, an HTTP reader and a readiness check all read the same ring, and they
// would otherwise each have to know not to show escape codes.
func (w *logWriter) render(line string) string {
	if !w.plain {
		return line
	}
	return ansi.Strip(line)
}
