// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"io"
	"os"

	"github.com/fatih/color"
	"golang.org/x/term"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

// listHeaders is the column layout of the service table.
//
// NAMESPACE comes first when a run covers more than one, because it is what the
// service name is scoped by: two rows can read "agent" and be different
// services, and the column that says which is the one the eye has to have first.
// It is absent otherwise — a column whose every cell repeats the same word is
// width, not information — which also keeps a single-namespace run's output
// exactly what it was before -a existed.
//
// STARTED is last because it is the column read least often — the state of a
// service is the STATE column, and the timestamp only dates it. DETAIL is not
// in the default layout at all: it is long, it is usually empty, and when it is
// not it explains a state the reader has already read. It is what -o wide is
// for.
func listHeaders(wide, namespace bool) []string {
	var headers []string
	if namespace {
		headers = append(headers, "NAMESPACE")
	}
	headers = append(headers, "SERVICE", "PORT", "PID", "UPDATE", "STATE", "STARTED")
	if wide {
		// DESCRIPTION before DETAIL: one is what the service is and the other is
		// what happened to it, and a column of prose is easier to read beside a
		// name than at the end of a row that is already long.
		headers = append(headers, "DESCRIPTION", "DETAIL")
	}
	return headers
}

// listCells renders one service as the cells of the list table, in the order
// listHeaders declares. The values are painted, not the headings: a coloured
// header is decoration, a coloured state is the thing being looked for.
func listCells(r svc.Result, wide, namespace bool, paint colorizer) []string {
	// UPDATE is yellow only when it asks for something: yes means the running
	// process is older than its binary, so a start would pick up a newer build.
	// An empty answer prints as "-" rather than a blank cell.
	update, fill := r.Update, noColour
	if update == "" {
		update = "-"
	}
	if r.Update == svc.UpdateYes {
		fill = color.FgYellow
	}
	var cells []string
	if namespace {
		cells = append(cells, r.Namespace)
	}
	cells = append(cells,
		r.Service,
		dash(r.Port),
		dash(r.PID),
		paint.paint(fill, update),
		paint.paint(stateColor(r.Summary), r.Summary),
		startedCell(r.StartedAt),
	)
	if wide {
		cells = append(cells, r.Description, r.Detail)
	}
	return cells
}

// noColour is what stateColor returns for a value that is shown plain. It is
// the zero Attribute, the one that emits nothing.
const noColour color.Attribute = color.Reset

// colorizer is the gate between the table and ANSI escapes: it is off when
// stdout is not a terminal — an MCP tool call captures it into a buffer, where
// escape sequences are noise a reader has to step around — and when NO_COLOR
// says so.
type colorizer bool

// paint wraps s in attr, and returns it untouched when the table is colourless,
// when the value has no colour of its own, or when it is empty: an escape
// sequence around nothing is still noise.
func (c colorizer) paint(attr color.Attribute, s string) string {
	if !bool(c) || attr == noColour || s == "" {
		return s
	}
	// EnableColor is not "colour, whatever the environment says" — that
	// decision was already made, by colorEnabled. It stops fatih/color from
	// making it a second time from a global this binary has already clobbered
	// (see colorEnabled), and it is what keeps a test of this table from
	// depending on whether the test process has a terminal.
	col := color.New(attr)
	col.EnableColor()
	return col.Sprint(s)
}

// stateColor maps a state to the colour its cell is shown in. A state with no
// colour is not an oversight: "stopped" is where a service rests, and the
// table is read by looking for the rows that are not resting.
//
// The names come from the service package rather than from string literals, so
// that adding a state there cannot silently produce an uncoloured one here.
//
// Foreground only, every one of them: a filled background turns the widest cell
// of every row into a block of colour and the table shouts, when all it needed
// to do was let the eye find "not running" without reading.
func stateColor(state string) color.Attribute {
	switch state {
	case svc.StateRunning:
		return color.FgGreen
	case svc.StateUnmanaged, svc.StatePlanned:
		// Serving (or about to be), but not on a handle this command owns:
		// worth noticing, not worth alarming.
		return color.FgCyan
	case svc.StateForeign, svc.StateCrashed, svc.StateFailed:
		return color.FgRed
	case svc.StateNoBin, svc.StateNoPort:
		// The two "something has to be fixed before this can be anything"
		// states: no binary to run, or no port to run it on.
		return color.FgYellow
	default:
		return noColour
	}
}

// statusColor maps the status word of a lifecycle line to its colour. The words
// are the ones the service package's reports render: success is green, a
// failure is red, and the two states that mean "nothing was done" are cyan —
// which is the distinction a reader is scanning for after a long run.
func statusColor(status string) color.Attribute {
	switch status {
	case "started", "restarted", "stopped", "built":
		return color.FgGreen
	case "failed":
		return color.FgRed
	case "planned", "skipped":
		return color.FgCyan
	default:
		return noColour
	}
}

// status is the Paint the runtime is given: it colours one word of a line, and
// only when the output is a terminal.
func (c colorizer) status(word, text string) string {
	return c.paint(statusColor(word), text)
}

// colorEnabled is the single switch for ANSI in the table: the header colour
// (through render) and the state cells (through colorizer) read it, so they
// cannot disagree and print coloured cells under a plain header.
//
// It is decided here rather than asked of fatih/color, because by the time a
// command runs the global that package consults has already been clobbered:
// the sysload command sets color.NoColor = false in an init(), and an init()
// runs whatever subcommand was asked for — including one whose output is being
// captured into an MCP tool result. The two facts that matter are the user's
// NO_COLOR and whether stdout is a terminal, and they are read here.
func colorEnabled() bool {
	return colorEnabledOn(os.Stdout)
}

// colorEnabledOn is colorEnabled for a writer that is not necessarily stdout:
// `compose up` prints to stderr, so that a run whose stdout is a pipe — `-o json`,
// or a caller capturing the payload — still shows a person a coloured board.
// Asking about stdout there would say "no colour" about a terminal it is not
// writing to.
//
// A writer that is not a file has no terminal to ask about, so it is not one.
func colorEnabledOn(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}
