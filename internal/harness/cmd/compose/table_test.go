// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"strings"
	"testing"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

const esc = "\x1b["

func TestListHeadersHideDetailUntilWide(t *testing.T) {
	narrow := listHeaders(false, false)
	want := []string{"SERVICE", "PORT", "PID", "UPDATE", "STATE", "STARTED"}
	if strings.Join(narrow, ",") != strings.Join(want, ",") {
		t.Fatalf("listHeaders(false) = %v, want %v", narrow, want)
	}
	if narrow[len(narrow)-1] != "STARTED" {
		t.Errorf("STARTED is not the last column of the default table: %v", narrow)
	}

	wide := listHeaders(true, false)
	if wide[len(wide)-1] != "DETAIL" {
		t.Errorf("wide does not end with DETAIL: %v", wide)
	}
	// The two columns -o wide adds are its whole difference: a run that does not
	// ask for them gets byte-identical output to the table that existed before
	// the columns did.
	if len(wide) != len(narrow)+2 {
		t.Errorf("wide changed more than its two columns: %v vs %v", wide, narrow)
	}
	if strings.Join(wide[:len(narrow)], ",") != strings.Join(narrow, ",") {
		t.Errorf("wide rearranged the default columns: %v vs %v", wide, narrow)
	}
}

func TestListCellsFollowTheHeaderOrder(t *testing.T) {
	r := svc.Result{
		Service: "iam", Port: 8180, PID: 4321, Update: svc.UpdateNo,
		Summary: svc.StateRunning, StartedAt: 1700000000, Detail: "why",
	}
	narrow := listCells(r, false, false, false)
	if len(narrow) != len(listHeaders(false, false)) {
		t.Fatalf("narrow row has %d cells for %d headers: %v", len(narrow), len(listHeaders(false, false)), narrow)
	}
	if narrow[5] != startedCell(r.StartedAt) {
		t.Errorf("STARTED cell = %q, want %q", narrow[5], startedCell(r.StartedAt))
	}
	if strings.Contains(strings.Join(narrow, " "), "why") {
		t.Errorf("the default table leaked DETAIL: %v", narrow)
	}

	wide := listCells(r, true, false, false)
	if len(wide) != len(listHeaders(true, false)) {
		t.Fatalf("wide row has %d cells for %d headers: %v", len(wide), len(listHeaders(true, false)), wide)
	}
	if wide[len(wide)-1] != "why" {
		t.Errorf("wide did not put DETAIL last: %v", wide)
	}
}

// TestTheNamespaceColumnAppearsOnlyWhenThereIsMoreThanOne is the invariant that
// keeps -a's cost at zero for everyone who does not use it: a run of one
// namespace must produce the table it produced before -a existed, cell for cell.
func TestTheNamespaceColumnAppearsOnlyWhenThereIsMoreThanOne(t *testing.T) {
	r := svc.Result{
		Namespace: "harness", Service: "agent", Port: 6666, PID: 99,
		Update: svc.UpdateNo, Summary: svc.StateRunning, StartedAt: 1700000000, Detail: "why",
	}

	for _, wide := range []bool{false, true} {
		alone := listCells(r, wide, false, colorizer(false))
		if len(alone) != len(listHeaders(wide, false)) {
			t.Fatalf("wide=%v: %d cells for %d headers", wide, len(alone), len(listHeaders(wide, false)))
		}
		if alone[0] != "agent" {
			t.Errorf("wide=%v: a single namespace is still prefixed with its name: %v", wide, alone)
		}
		for _, cell := range alone {
			if cell == "harness" {
				t.Errorf("wide=%v: the namespace leaked into a single-namespace table: %v", wide, alone)
			}
		}

		shared := listCells(r, wide, true, colorizer(false))
		headers := listHeaders(wide, true)
		if len(shared) != len(headers) {
			t.Fatalf("wide=%v: %d cells for %d headers", wide, len(shared), len(headers))
		}
		if headers[0] != "NAMESPACE" {
			t.Errorf("NAMESPACE is not the first column: %v", headers)
		}
		if shared[0] != "harness" || shared[1] != "agent" {
			t.Errorf("the first two cells are %q, %q; want the namespace then the service", shared[0], shared[1])
		}
	}
}

func TestStateColourMarksEveryStateButStopped(t *testing.T) {
	// Every state the service package can report must be accounted for here: a
	// new one would otherwise show up uncoloured and nobody would notice.
	for _, state := range []string{
		svc.StateRunning, svc.StateUnmanaged, svc.StateForeign,
		svc.StateCrashed, svc.StateStopped, svc.StateNoBin, svc.StateNoPort,
		svc.StatePlanned, svc.StateFailed,
	} {
		cell := colorizer(true).paint(stateColor(state), state)
		coloured := strings.Contains(cell, esc)
		if state == svc.StateStopped {
			if coloured {
				t.Errorf("stopped is coloured (%q); it is the resting state", cell)
			}
			continue
		}
		if !coloured {
			t.Errorf("%s is not coloured; it would be invisible as a state", state)
		}
	}
}

func TestColourIsForegroundOnly(t *testing.T) {
	// A background fill is the one thing the table must never do: it would
	// colour the widest cell of every row and the columns stop reading as
	// columns. Foreground codes are 30–39; 40–49 are backgrounds.
	for _, state := range []string{svc.StateRunning, svc.StateForeign, svc.StateNoBin} {
		cell := colorizer(true).paint(stateColor(state), state)
		for _, m := range strings.Split(cell, "\x1b[")[1:] {
			code := m[:strings.IndexByte(m, 'm')]
			for _, part := range strings.Split(code, ";") {
				switch part {
				case "40", "41", "42", "43", "44", "45", "46", "47", "48", "49":
					t.Fatalf("%s uses a background colour: %q", state, cell)
				}
			}
		}
	}
}

func TestColorizerOffEmitsNoEscapes(t *testing.T) {
	// The palette is explicitly enabled below, so what suppresses the escapes
	// is the colorizer's own gate and nothing else.
	r := svc.Result{
		Service: "agent", Port: 6666, PID: 99, Update: svc.UpdateYes,
		Summary: svc.StateCrashed, Detail: "the process this command started is gone",
	}
	for _, wide := range []bool{false, true} {
		for _, cell := range listCells(r, wide, false, colorizer(false)) {
			if strings.Contains(cell, esc) {
				t.Errorf("colour is off but a cell carries an escape: %q", cell)
			}
		}
	}
}

func TestColorizerLeavesEmptyCellsAlone(t *testing.T) {
	// A state that is empty — a failed build with no detail, a dash — must not
	// become a pair of escape sequences with nothing between them.
	if got := colorizer(true).paint(stateColor(svc.StateRunning), ""); got != "" {
		t.Errorf("an empty value was painted: %q", got)
	}
}

func TestColorEnabledHonoursTheEnvironment(t *testing.T) {
	// This is the switch that keeps ANSI out of an MCP tool result, so it is
	// worth pinning: NO_COLOR, a dumb terminal, and a stdout that is not a
	// terminal all turn it off.
	t.Setenv("NO_COLOR", "1")
	if colorEnabled() {
		t.Error("NO_COLOR=1 still enabled colour")
	}

	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if colorEnabled() {
		t.Error("TERM=dumb still enabled colour")
	}

	t.Setenv("TERM", "xterm-256color")
	// go test captures stdout into a pipe, so this is the "not a terminal" case.
	if colorEnabled() {
		t.Error("colour was enabled while stdout is not a terminal")
	}
}
