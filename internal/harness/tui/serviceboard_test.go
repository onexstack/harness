// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// ansiPattern matches the style codes the view is built from. Assertions are
// made against the words rather than the escape sequences, because what a
// reader sees is the words.
var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

func plain(s string) string { return ansiPattern.ReplaceAllString(s, "") }

// boardFor builds a board over a fixed set of rows; it is the model without the
// program, which is what makes the rendering testable without a terminal.
func boardFor(rows []BoardRow, canceled *bool) *boardModel {
	raw := NewLogView(0)
	return newBoardModel(raw, BoardOptions{
		Title:   "harness compose up · test",
		Refresh: func() []BoardRow { return rows },
	}, func() {
		if canceled != nil {
			*canceled = true
		}
	})
}

// boardWith is boardFor with the extra things the driver can supply — an info
// callback, a dependency graph, the signals — and a place to record what a key
// asked for.
func boardWith(t *testing.T, rows []BoardRow, adjust func(*BoardOptions)) (*boardModel, *string) {
	t.Helper()
	var asked string
	raw := NewLogView(0)
	o := BoardOptions{
		Title:   "harness compose up · test",
		Refresh: func() []BoardRow { return rows },
		OnCommand: func(name, verb string) {
			asked = name + " " + verb
		},
	}
	if adjust != nil {
		adjust(&o)
	}
	m := newBoardModel(raw, o, func() {})
	// Sized and ticked, so that the board is the one a reader would be looking
	// at: rows arrive through the refresh, and a key pressed before the first
	// tick is a key on an empty list.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(boardTickMessage{})
	return m, &asked
}

// press sends one key to the board.
func press(m *boardModel, r rune) {
	key := tea.KeyPressMsg{Code: r, Text: string(r)}
	if r == 0 {
		key = tea.KeyPressMsg{Code: tea.KeyEnter}
	}
	m.Update(key)
}

func render(m *boardModel) string {
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(boardTickMessage{})
	return plain(m.View().Content)
}

// TestTheBoardShowsEveryProcessAndWhatItIsDoing is the board's two readings of
// the same processes: the one line it keeps for the process under the cursor
// while the log has the rest of the screen, and the whole list, which is what
// the space bar is for.
func TestTheBoardShowsEveryProcessAndWhatItIsDoing(t *testing.T) {
	rows := []BoardRow{
		{ID: "agent", Port: 8188, State: "Running", Ready: true, PID: 41},
		{ID: "chat", Port: 9180, State: "Restarting", Restarts: 3, Detail: "exit 2 after 1s; retrying in 4s"},
	}
	m := boardFor(rows, nil)
	m.Update(BoardMessage{Kind: "log", Process: "agent", Line: "hello from the service"})

	got := render(m)
	for _, want := range []string{
		"harness compose up · test",
		"agent", "8188", "ready", // the process the cursor is on
		"hello from the service", // and what a process said
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the folded board does not show %q:\n%s", want, got)
		}
	}

	// The other processes are one keystroke away, and that keystroke costs the
	// log: the list is the pane, so both cannot be on the screen at once.
	press(m, ' ')
	got = render(m)
	for _, want := range []string{
		"agent",
		"chat", "9180", "restarting", "3 restarts", // one that is not doing well
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the open list does not show %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "hello from the service") {
		t.Errorf("the open list was drawn over a log that is still there:\n%s", got)
	}
}

// TestPinningShowsOneProcessesLog is the board's main affordance: twelve
// processes writing at once is not readable, and the answer is to be able to
// ask for one.
func TestPinningShowsOneProcessesLog(t *testing.T) {
	rows := []BoardRow{
		{ID: "agent", State: "Running", Ready: true},
		{ID: "chat", State: "Running", Ready: true},
	}
	m := boardFor(rows, nil)
	m.Update(BoardMessage{Kind: "log", Process: "agent", Line: "from agent"})
	m.Update(BoardMessage{Kind: "log", Process: "chat", Line: "from chat"})

	// Everything, until something is pinned.
	if got := render(m); !strings.Contains(got, "from agent") || !strings.Contains(got, "from chat") {
		t.Errorf("the unpinned pane does not show both processes:\n%s", got)
	}

	// Select chat and pin it.
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	got := render(m)
	if !strings.Contains(got, "from chat") {
		t.Errorf("the pinned pane does not show chat's log:\n%s", got)
	}
	if strings.Contains(got, "from agent") {
		t.Errorf("the pinned pane still shows another process's log:\n%s", got)
	}

	// And back to everything.
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if got := render(m); !strings.Contains(got, "from agent") {
		t.Errorf("unpinning did not go back to every process:\n%s", got)
	}
}

func TestTheFilterNarrowsTheLogPane(t *testing.T) {
	m := boardFor([]BoardRow{{ID: "agent", State: "Running", Ready: true}}, nil)
	m.Update(BoardMessage{Kind: "log", Process: "agent", Line: "level=INFO listening"})
	m.Update(BoardMessage{Kind: "log", Process: "agent", Line: "level=ERROR could not bind"})

	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	for _, r := range "ERROR" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	got := render(m)
	if strings.Contains(got, "listening") {
		t.Errorf("the filter did not narrow the pane:\n%s", got)
	}
	if !strings.Contains(got, "could not bind") {
		t.Errorf("the filter hid the line it was for:\n%s", got)
	}
}

// TestCtrlCStopsTheRun pins the reading of Ctrl-C this board has and the PRD
// dashboard next door does not: it is how a supervisor is told to stop, so it
// cancels the run rather than only leaving the screen.
func TestCtrlCStopsTheRun(t *testing.T) {
	canceled := false
	m := boardFor([]BoardRow{{ID: "agent", State: "Running"}}, &canceled)

	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !canceled {
		t.Error("Ctrl-C did not cancel the run")
	}
	if cmd == nil {
		t.Error("Ctrl-C did not ask the program to quit")
	}
}

// TestTheBoardAsksTheDriverToActOnTheSelectedProcess: the board cannot restart
// anything itself — that belongs to whatever is supervising — so its job is to
// say which process and which verb, and this is that contract.
func TestTheBoardAsksTheDriverToActOnTheSelectedProcess(t *testing.T) {
	type call struct{ name, verb string }
	var calls []call

	raw := NewLogView(0)
	m := newBoardModel(raw, BoardOptions{
		Refresh: func() []BoardRow {
			return []BoardRow{{ID: "agent"}, {ID: "chat"}}
		},
		OnCommand: func(name, verb string) { calls = append(calls, call{name, verb}) },
	}, func() {})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	m.Update(boardTickMessage{})

	m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})

	want := []call{{"agent", "restart"}, {"chat", "stop"}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("asked the driver for %v, want %v", calls, want)
	}
}

// TestTheHelpKeyShowsTheKeys is the one screen a reader can ask for by name:
// every key this board answers to is listed there, which is what makes the list
// the thing to check against the code when a key is added.
func TestTheHelpKeyShowsTheKeys(t *testing.T) {
	m := boardFor([]BoardRow{{ID: "agent", State: "Running", Ready: true}}, nil)
	m.Update(BoardMessage{Kind: "log", Process: "agent", Line: "a line of output"})

	m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	got := render(m)
	for _, want := range []string{"帮助", "重启", "停止", "过滤"} {
		if !strings.Contains(got, want) {
			t.Errorf("the help screen does not mention %q:\n%s", want, got)
		}
	}
	// The log is what it replaced, so it must not also be there.
	if strings.Contains(got, "a line of output") {
		t.Errorf("the help screen did not replace the log pane:\n%s", got)
	}

	m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	if got := render(m); !strings.Contains(got, "a line of output") {
		t.Errorf("pressing ? again did not bring the log back:\n%s", got)
	}
}

// TestQStopsTheRunLikeCtrlC: there is no way to leave this command that is not
// also a stop, so the two keys have to mean the same thing.
func TestQStopsTheRunLikeCtrlC(t *testing.T) {
	canceled := false
	m := boardFor([]BoardRow{{ID: "agent", State: "Running"}}, &canceled)

	_, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if !canceled {
		t.Error("q did not cancel the run")
	}
	if cmd == nil {
		t.Error("q did not ask the program to quit")
	}
}

// TestTheBoardForgetsWhenToldTo: the driver's "clear" is the supervisor having
// thrown a process's output away, and a pane that kept the lines would be
// showing a copy of something that no longer exists anywhere else.
func TestTheBoardForgetsWhenToldTo(t *testing.T) {
	m := boardFor([]BoardRow{{ID: "agent", State: "Running"}}, nil)
	m.apply(BoardMessage{Kind: "log", Process: "agent", Line: "one"})
	if got := m.logs["agent"].String(); got != "one" {
		t.Fatalf("the board did not record the line: %q", got)
	}
	m.apply(BoardMessage{Kind: "clear", Process: "agent"})
	if got := m.logs["agent"].String(); got != "" {
		t.Errorf("the board kept %q after a clear", got)
	}
	// A clear for a process the board never showed is not a panic, and not a
	// reason to stop drawing either.
	m.apply(BoardMessage{Kind: "clear", Process: "nosuch"})
	if got := render(m); !strings.Contains(got, "agent") {
		t.Errorf("the board stopped drawing after a clear:\n%s", got)
	}
}

func TestTheBoardSurvivesAnEmptyRun(t *testing.T) {
	m := boardFor(nil, nil)
	// Before anything has been reported, the rows are empty: the view must
	// still render, and must say something rather than nothing.
	if got := render(m); !strings.Contains(got, "starting") {
		t.Errorf("an empty board says nothing:\n%s", got)
	}
}

// TestTwoCheckoutsWithTheSameServiceNameStayApart is what a run over several
// checkouts needs of this package, and the whole of what it needs: the ids are
// identities and this board never parses one, so two `agent`s are two processes
// with two logs, two pins and two rows' worth of commands.
func TestTwoCheckoutsWithTheSameServiceNameStayApart(t *testing.T) {
	m, asked := boardWith(t, []BoardRow{
		{ID: "onex/agent", State: "Running", Ready: true},
		{ID: "harness/agent", State: "Running", Ready: true},
	}, nil)
	m.Update(BoardMessage{Kind: "log", Process: "onex/agent", Line: "from the left"})
	m.Update(BoardMessage{Kind: "log", Process: "harness/agent", Line: "from the right"})

	if len(m.logs) != 2 {
		t.Errorf("the board kept %d logs for two processes", len(m.logs))
	}
	// The merged stream says which checkout spoke: two services of one name is
	// exactly the case where a bare name is not enough to place a line.
	if got := m.merged.String(); !strings.Contains(got, "onex/agent from the left") {
		t.Errorf("the merged log does not place the line:\n%s", got)
	}

	// Pinning one is pinning one.
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got := render(m)
	if !strings.Contains(got, "from the left") {
		t.Errorf("the pinned pane does not show the pinned process's log:\n%s", got)
	}
	if strings.Contains(got, "from the right") {
		t.Errorf("the pinned pane shows the other checkout's log too:\n%s", got)
	}

	// And the commands name the one under the cursor, checkout and all.
	press(m, 'r')
	if *asked != "onex/agent restart" {
		t.Errorf("r asked the driver for %q", *asked)
	}
}
