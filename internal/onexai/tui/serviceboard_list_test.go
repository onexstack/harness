// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	ansi "github.com/charmbracelet/x/ansi"
)

// listBoard is a board with n processes, sized like a terminal, with the list
// open: the starting point of most of what is in this file.
func listBoard(t *testing.T, n int) *boardModel {
	t.Helper()
	rows := processRows(n)
	m, _ := boardWith(t, rows, nil)
	press(m, ' ')
	return m
}

// processRows names n processes the way a catalog would, all of them healthy so
// that nothing in these tests depends on the warning line.
func processRows(n int) []BoardRow {
	rows := make([]BoardRow, n)
	for i := range rows {
		rows[i] = BoardRow{ID: fmt.Sprintf("svc%02d", i), Port: 8000 + i, State: "Running", Ready: true}
	}
	return rows
}

// TestTheProcessListDoesNotEatTheLogPane is the whole reason the list is behind
// a key: a board that draws every service it supervises leaves the log four
// lines on a terminal with a dozen of them, and the log is why anybody is
// watching.
func TestTheProcessListDoesNotEatTheLogPane(t *testing.T) {
	many, _ := boardWith(t, processRows(20), nil)
	two, _ := boardWith(t, processRows(2), nil)

	// 30 lines less the furniture: title, blank, the selection row, two rules,
	// the blank between them and the hint.
	for _, m := range []*boardModel{many, two} {
		if got := m.vp.Height(); got != 23 {
			t.Errorf("the log pane is %d lines, want 23", got)
		}
	}
	if got := strings.Count(plain(many.View().Content), "svc"); got != 1 {
		t.Errorf("the folded board draws %d processes, want the one under the cursor:\n%s",
			got, plain(many.View().Content))
	}
}

// TestTheFrameFitsTheTerminal: the frame is drawn into a screen of exactly the
// terminal's size, so a frame taller than that loses its bottom — the hint line,
// or the finished line under it, which are the two that say how to get out. The
// pane is the only part of the frame that is sized rather than counted, so this
// is where the arithmetic shows.
func TestTheFrameFitsTheTerminal(t *testing.T) {
	for _, stats := range []string{"", "12/12 running · 268 MiB · 12% cpu"} {
		for _, size := range [][2]int{{40, 12}, {60, 24}, {80, 30}, {200, 50}} {
			w, h := size[0], size[1]
			m, _ := boardWith(t, processRows(12), nil)
			if stats != "" {
				m.apply(BoardMessage{Kind: "stats", Line: stats})
			}
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			m.Update(boardTickMessage{})
			for _, open := range []bool{false, true} {
				if open {
					press(m, ' ')
				}
				lines := strings.Split(m.View().Content, "\n")
				if len(lines) > h {
					t.Errorf("%dx%d with the list open=%v draws %d lines:\n%s",
						w, h, open, len(lines), plain(m.View().Content))
				}
				// ...and the frame is the terminal, not a fraction of it: the
				// pane takes everything the furniture does not.
				if len(lines) < h-2 {
					t.Errorf("%dx%d with the list open=%v draws only %d lines of %d:\n%s",
						w, h, open, len(lines), h, plain(m.View().Content))
				}
				if open {
					press(m, ' ')
				}
			}
		}
	}
}

// TestTheSpaceBarOpensTheListAndGivesItBack: the list is a pane over the log, so
// closing it has to give the log back exactly as it was — anything else and a
// reader would lose their place for looking at the process list.
func TestTheSpaceBarOpensTheListAndGivesItBack(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{
		{ID: "agent", State: "Running", Ready: true},
		{ID: "chat", State: "Running", Ready: true},
	}, nil)
	m.Update(BoardMessage{Kind: "log", Process: "chat", Line: "chat is up"})

	press(m, ' ')
	got := render(m)
	if !strings.Contains(got, "agent") || !strings.Contains(got, "chat") {
		t.Errorf("the list does not show every process:\n%s", got)
	}
	if strings.Contains(got, "chat is up") {
		t.Errorf("the open list did not cover the log:\n%s", got)
	}

	press(m, ' ')
	if m.view != viewLog {
		t.Fatalf("space left the board in view %d, want the log", m.view)
	}
	if got := render(m); !strings.Contains(got, "chat is up") {
		t.Errorf("the log did not come back when the list closed:\n%s", got)
	}
}

// TestTheListScrollsUnderTheCursor: the pane follows the cursor rather than the
// other way round — the cursor is what the commands act on — and it follows it
// by as little as it can. A list that jumped a screen every time the cursor
// touched its bottom edge would be unreadable while walking down it, which is
// exactly when somebody is reading it.
func TestTheListScrollsUnderTheCursor(t *testing.T) {
	m := listBoard(t, 40)
	if got := m.vp.YOffset(); got != 0 {
		t.Fatalf("the list opened scrolled to %d, want the top", got)
	}

	// A page down is a page of processes: the pane is 23 lines, so 22 of them.
	m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.cursor != 22 {
		t.Errorf("a page down put the cursor on %d, want 22", m.cursor)
	}
	// Still on the first screen, so nothing has scrolled yet.
	if got := m.vp.YOffset(); got != 0 {
		t.Errorf("the list scrolled to %d before the cursor left the pane", got)
	}

	// One line further and it scrolls by exactly the one line.
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.cursor != 23 {
		t.Fatalf("the cursor is on %d, want 23", m.cursor)
	}
	if got := m.vp.YOffset(); got != 1 {
		t.Errorf("the list is scrolled to %d, want 1: it should follow the cursor one line at a time, not jump to it", got)
	}
	got := render(m)
	if !strings.Contains(got, "svc23") {
		t.Errorf("the row the cursor is on is not on the screen:\n%s", got)
	}
	if strings.Contains(got, "svc00") {
		t.Errorf("the list kept a row that scrolled away:\n%s", got)
	}

	// And the end of the list, which is two keystrokes rather than thirty.
	m.Update(tea.KeyPressMsg{Code: 'G', Text: "G"})
	if m.cursor != 39 || !strings.Contains(render(m), "svc39") {
		t.Errorf("G put the cursor on %d and did not bring the last row into view", m.cursor)
	}
}

// TestEnterInTheListPinsAndFolds: choosing a process is what choosing one means
// everywhere else on this board — the log pane shows that process — and the list
// gets out of the way of the log it just chose.
func TestEnterInTheListPinsAndFolds(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{
		{ID: "agent", State: "Running", Ready: true},
		{ID: "chat", State: "Running", Ready: true},
	}, nil)
	m.Update(BoardMessage{Kind: "log", Process: "agent", Line: "from agent"})
	m.Update(BoardMessage{Kind: "log", Process: "chat", Line: "from chat"})

	press(m, ' ')
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.view != viewLog {
		t.Fatal("choosing a process left the list open")
	}
	if m.pinned != "chat" {
		t.Fatalf("the chosen process is %q, want chat", m.pinned)
	}
	got := render(m)
	if !strings.Contains(got, "from chat") || strings.Contains(got, "from agent") {
		t.Errorf("the pane is not showing the chosen process's log:\n%s", got)
	}
}

// TestEscInTheListKeepsThePin: esc means "leave this pane", which is what it
// means on the other panes too. The log pane's esc — which also unpins — belongs
// to the log pane, where the pin is the thing being looked at.
func TestEscInTheListKeepsThePin(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{
		{ID: "agent", State: "Running", Ready: true},
		{ID: "chat", State: "Running", Ready: true},
	}, nil)
	press(m, 0) // enter: pin the process under the cursor
	if m.pinned != "agent" {
		t.Fatalf("enter pinned %q, want agent", m.pinned)
	}

	press(m, ' ')
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.view != viewLog {
		t.Error("esc did not close the list")
	}
	if m.pinned != "agent" {
		t.Errorf("esc in the list unpinned %q", m.pinned)
	}
}

// TestTheCommandKeysActOnTheListCursor: the list is where a reader can act on
// several processes in a row — restart the two that are wedged, stop the one
// that is not needed — without going back through the log pane between them.
func TestTheCommandKeysActOnTheListCursor(t *testing.T) {
	m, asked := boardWith(t, []BoardRow{
		{ID: "agent", State: "Running", Ready: true},
		{ID: "chat", State: "Running", Ready: true},
	}, nil)

	press(m, ' ')
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	press(m, 'r')
	if *asked != "chat restart" {
		t.Errorf("r in the list asked for %q, want chat restart", *asked)
	}
	if m.view != viewList {
		t.Error("restarting closed the list: a second process then costs two keystrokes")
	}
}

// TestTheBoardNamesTheProcessesThatNeedAttention: folded down to one line, the
// board would otherwise hide the two things the totals line cannot say — a
// process that failed for good, and one that is running but has gone quiet — and
// a reader would have to open the list on a hunch to find out.
func TestTheBoardNamesTheProcessesThatNeedAttention(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{
		{ID: "agent", State: "Running", Ready: true},
		{ID: "chat", State: "Error", Detail: "exit 2"},
		{ID: "media", State: "Running", Ready: true, Silent: "3m0s"},
		{ID: "db", State: "Running", Ready: true, Paused: true},
	}, nil)

	got := render(m)
	if !strings.Contains(got, "⚠ 2 个服务需要关注：chat、media") {
		t.Errorf("the board does not name what needs attention:\n%s", got)
	}
	// Paused is not a problem, it is an instruction; and a process that is merely
	// between two states is already the gap in "N/M running".
	if strings.Contains(got, "db") {
		t.Errorf("a paused process was named as needing attention:\n%s", got)
	}

	// Nothing wrong, nothing said: the line is for exceptions, and a warning that
	// is always there is one nobody reads.
	quiet, _ := boardWith(t, processRows(3), nil)
	if got := render(quiet); strings.Contains(got, "⚠") {
		t.Errorf("the board warns about a healthy project:\n%s", got)
	}

	// The list says it for itself, one line per process, so the sentence is not
	// repeated over it.
	press(m, ' ')
	if got := render(m); strings.Contains(got, "⚠") {
		t.Errorf("the open list also carries the attention line:\n%s", got)
	}
}

// TestTheAttentionLineNamesAtMostThree: it shares a line with the process under
// the cursor, and a warning that pushed the selection off it would be trading
// one thing a reader needs for another.
func TestTheAttentionLineNamesAtMostThree(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{
		{ID: "one", State: "Error"},
		{ID: "two", State: "Error"},
		{ID: "three", State: "Error"},
		{ID: "four", State: "Error"},
	}, nil)

	got := render(m)
	if !strings.Contains(got, "⚠ 4 个服务需要关注：one、two、three 等") {
		t.Errorf("the attention line is not what it should be:\n%s", got)
	}
}

// TestTheSelectionRowNeverWraps: the frame is drawn into a screen of a fixed
// size, so anything wider than the terminal loses its right end — and the row
// the reader is looking at is the last thing that should. It is cut here
// instead, in an order that keeps the process and drops the detail.
func TestTheSelectionRowNeverWraps(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{{
		ID:     "agent",
		State:  "Error",
		Detail: strings.Repeat("退出码 2；正在重试 ", 8),
	}}, nil)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m.Update(boardTickMessage{})

	var selection string
	for _, line := range strings.Split(plain(m.View().Content), "\n") {
		if strings.Contains(line, "agent") {
			selection = line
		}
	}
	if selection == "" {
		t.Fatal("the selection row is not on the board")
	}
	if w := ansi.StringWidth(selection); w > 40 {
		t.Errorf("the selection row is %d columns wide on a 40-column terminal:\n%s", w, selection)
	}
	if !strings.Contains(selection, "⚠") {
		t.Errorf("the warning was cut away instead of the row:\n%s", selection)
	}
	if !strings.Contains(selection, "agent") {
		t.Errorf("the row was cut away instead of being shortened:\n%s", selection)
	}
}

// TestSpaceIsACharacterWhileAFilterIsBeingTyped: the space bar is a key of this
// board until the reader says they are typing, and then it is a character.
func TestSpaceIsACharacterWhileAFilterIsBeingTyped(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{{ID: "agent", State: "Running", Ready: true}}, nil)

	press(m, '/')
	press(m, ' ')
	if m.view == viewList {
		t.Error("space opened the list while a filter was being typed")
	}
	if m.filter != " " {
		t.Errorf("the filter is %q, want a space", m.filter)
	}
}

// TestTheListFollowsTheRowsTheDriverSends: the rows are read through the
// driver's refresh on every tick, and the list is a pane like any other — a list
// that only read them once would be a list of processes from whenever the space
// bar was pressed.
func TestTheListFollowsTheRowsTheDriverSends(t *testing.T) {
	rows := []BoardRow{{ID: "agent", State: "Running", Ready: true}}
	m := newBoardModel(NewLogView(0), BoardOptions{
		Refresh: func() []BoardRow { return rows },
	}, func() {})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(boardTickMessage{})

	press(m, ' ')
	rows = append(rows, BoardRow{ID: "media", State: "Running", Ready: true})
	m.Update(boardTickMessage{})

	if got := plain(m.View().Content); !strings.Contains(got, "media") {
		t.Errorf("the open list does not follow the driver's rows:\n%s", got)
	}
}
