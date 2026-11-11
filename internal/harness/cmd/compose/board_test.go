// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
)

// at is one instant, so that every expectation below can spell the timestamp it
// will contain.
var at = time.Date(2026, 3, 4, 15, 4, 5, 0, time.Local)

func newHeadless(paint colorizer) (*headless, *bytes.Buffer) {
	var buf bytes.Buffer
	return &headless{w: &buf, width: 5, paint: paint}, &buf
}

// TestHeadlessPrintsWhatTheProcessesSaid: without a terminal, a process's own
// output is the only account of why a service did not come up. The state says
// "Error"; the line above it says which file could not be opened.
func TestHeadlessPrintsWhatTheProcessesSaid(t *testing.T) {
	h, out := newHeadless(colorizer(false))
	h.line(engine.Event{Kind: engine.EventLog, Process: "agent", Line: "listening on :8188", At: at})

	if got, want := out.String(), "[15:04:05] agent listening on :8188\n"; got != want {
		t.Errorf("headless log line = %q, want %q", got, want)
	}
}

// TestHeadlessLogLinesLineUpWithTheStates: one column, one prefix, so that a run
// whose output is being read in a CI log can be scanned rather than parsed.
func TestHeadlessLogLinesLineUpWithTheStates(t *testing.T) {
	h, out := newHeadless(colorizer(false))
	h.line(engine.Event{
		Kind: engine.EventState, Process: "agent", To: "Running", Detail: "ready", At: at,
	})
	h.line(engine.Event{Kind: engine.EventLog, Process: "agent", Line: "hello", At: at})

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines:\n%s", len(lines), out.String())
	}
	for _, l := range lines {
		if !strings.HasPrefix(l, "[15:04:05] agent ") {
			t.Errorf("line %q does not begin with the same prefix as its neighbours", l)
		}
	}
	// The state line keeps the words it had before a process's output was shown
	// at all: this command's own reporting is not what changed. The state is
	// padded to eleven columns, which is where the run of spaces comes from.
	if want := "[15:04:05] agent " + fmt.Sprintf("%-11s", "Running") + "  ready"; lines[0] != want {
		t.Errorf("state line = %q, want %q", lines[0], want)
	}
}

// TestHeadlessStaysPlainWhenTheWriterIsNotATerminal is the gate that keeps
// escapes out of a captured log. The colour decision is made by the caller
// (colorEnabledOn), and the painter is what honours it.
func TestHeadlessStaysPlainWhenTheWriterIsNotATerminal(t *testing.T) {
	h, out := newHeadless(colorizer(false))
	h.line(engine.Event{Kind: engine.EventLog, Process: "agent", Line: "hello", At: at})

	if strings.Contains(out.String(), "\x1b") {
		t.Errorf("a non-terminal run was coloured: %q", out.String())
	}
}

func TestHeadlessColoursTheProcessName(t *testing.T) {
	h, out := newHeadless(colorizer(true))
	h.line(engine.Event{Kind: engine.EventLog, Process: "agent", Line: "hello", At: at})

	// The name is what carries the colour, and the line after it is untouched:
	// a process's output is not this command's to repaint.
	if !strings.Contains(out.String(), "\x1b[") {
		t.Errorf("the name was not coloured: %q", out.String())
	}
	if !strings.HasSuffix(out.String(), "hello\n") {
		t.Errorf("the line itself was wrapped: %q", out.String())
	}
}

// TestAProcessIsTheSameColourEverywhere: the colour is a hash of the name, so
// two runs and two people's terminals agree about which service is which —
// without a table anywhere that would have to be kept in step.
func TestAProcessIsTheSameColourEverywhere(t *testing.T) {
	agent := nameColor("agent")
	if agent != nameColor("agent") {
		t.Error("the same name got two colours")
	}
	if nameColor("") != noColour {
		t.Error("a nameless event was given a colour")
	}
	// Not a distribution test: what matters is that the palette is being
	// consulted at all, which two different names would not show if the function
	// returned a constant.
	seen := map[any]bool{}
	for _, n := range []string{"agent", "iam", "jobserver", "mqserver", "content", "media", "notify"} {
		seen[nameColor(n)] = true
	}
	if len(seen) < 2 {
		t.Error("every process got the same colour")
	}
}

// TestATruncatedLogTellsTheBoardToForget: the supervisor throwing a process's
// output away is a thing a reader has to see, or the pane keeps showing lines
// that no longer exist.
func TestATruncatedLogTellsTheBoardToForget(t *testing.T) {
	message, ok := toBoard(engine.Event{Kind: engine.EventLog, Process: "agent", Truncated: true})
	if !ok || message.Kind != "clear" || message.Process != "agent" {
		t.Fatalf("toBoard(truncated) = (%+v, %v), want a clear for agent", message, ok)
	}
	// And an ordinary line is still a line.
	message, ok = toBoard(engine.Event{Kind: engine.EventLog, Process: "agent", Line: "hi"})
	if !ok || message.Kind != "log" || message.Line != "hi" {
		t.Fatalf("toBoard(log) = (%+v, %v)", message, ok)
	}
}

// TestTheHeadlessColumnHoldsQualifiedNames: without a terminal the process name
// is the column every line is aligned on, and a run over several checkouts puts
// a longer name in it — measuring the bare name would leave every column one
// checkout short.
func TestTheHeadlessColumnHoldsQualifiedNames(t *testing.T) {
	h := &headless{w: io.Discard, multi: true}
	h.fit([]engine.ProcessState{{Name: "agent"}}, "harness")
	if got, want := h.width, len("harness/agent"); got != want {
		t.Errorf("the column is %d wide, want %d", got, want)
	}

	one := &headless{w: io.Discard}
	one.fit([]engine.ProcessState{{Name: "agent"}}, "harness")
	if got, want := one.width, len("agent"); got != want {
		t.Errorf("a run of one measured %d, want %d", got, want)
	}
}
