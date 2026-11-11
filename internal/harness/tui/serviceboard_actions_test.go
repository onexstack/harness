// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"strings"
	"testing"
)

// TestTheProjectKeysAskForTheWholeRun: `r` and `s` act on the process under the
// cursor, and these two act on all of them — restarting the stack somebody
// changed, rebuilding it when they changed the code. The board names no process
// when it asks, because there is none to name: the verbs are the whole of what
// is being asked for.
func TestTheProjectKeysAskForTheWholeRun(t *testing.T) {
	m, asked := boardWith(t, processRows(3), nil)

	press(m, 'R')
	if *asked != " restart-all" {
		t.Errorf("R asked the driver for %q, want a restart-all with no process", *asked)
	}

	// The build key answers the lowercase one too. The button says "B", and a
	// person reading a button that says "B" types b — a key that then did
	// nothing would be a key that looks broken, and there is nothing else on
	// this board the lowercase b could mean.
	for _, key := range []rune{'B', 'b'} {
		*asked = ""
		press(m, key)
		if *asked != " rebuild-all" {
			t.Errorf("%q asked the driver for %q, want a rebuild-all with no process", key, *asked)
		}
	}

	// The restart key does not, and cannot: the lowercase one is the
	// per-process restart, and one letter meaning two things is a letter a
	// reader cannot use.
	*asked = ""
	press(m, 'r')
	if *asked != "svc00 restart" {
		t.Errorf("r asked the driver for %q, want the process under the cursor restarted", *asked)
	}
}

// TestTheProjectKeysWorkFromTheOpenList: the list is where a reader is when they
// are looking at the whole project, so it is the last place these two should
// stop working — and the list owns the keys that mean something different inside
// it, which these are not.
func TestTheProjectKeysWorkFromTheOpenList(t *testing.T) {
	m, asked := boardWith(t, processRows(3), nil)
	press(m, ' ')
	press(m, 'R')

	if *asked != " restart-all" {
		t.Errorf("R in the list asked the driver for %q", *asked)
	}
	if m.view != viewList {
		t.Error("asking for a whole-project restart closed the list")
	}
}

// TestTheButtonsAreOnTheBoard: a key nobody can see is a key nobody presses.
// They are the first thing on the bottom line, because the line is cut at the
// terminal's right edge rather than wrapped and its end is what falls off.
func TestTheButtonsAreOnTheBoard(t *testing.T) {
	m, _ := boardWith(t, processRows(3), nil)

	got := render(m)
	for _, want := range []string{"[R 重启全部]", "[B 编译重启]"} {
		if !strings.Contains(got, want) {
			t.Errorf("the board does not show %q:\n%s", want, got)
		}
	}
	// Before the key list, so that a narrow terminal takes the tail of the keys
	// rather than the buttons.
	hint := plain(m.hint())
	if i, j := strings.Index(hint, "[R 重启全部]"), strings.Index(hint, "↑↓ select"); i < 0 || i > j {
		t.Errorf("the buttons are not ahead of the key list:\n%s", hint)
	}
}

// TestTheBoardSaysWhichLogThePaneIsShowing: the merged stream and one process's
// stream look alike whenever the pinned one is the only one talking, and the key
// out of "all of them" is not the key that got you in. Both states are named,
// and each names the way to the other.
func TestTheBoardSaysWhichLogThePaneIsShowing(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{
		{ID: "agent", State: "Running", Ready: true},
		{ID: "chat", State: "Running", Ready: true},
	}, nil)

	if got := plain(m.hint()); !strings.Contains(got, "showing all processes") {
		t.Errorf("the merged log does not say it is the merged log:\n%s", got)
	}

	// Enter pins the one under the cursor, and the line says so — including how
	// to get back.
	press(m, 0)
	got := plain(m.hint())
	if !strings.Contains(got, "showing agent") {
		t.Errorf("a pinned log does not say what it is showing:\n%s", got)
	}
	if !strings.Contains(got, "a for all") {
		t.Errorf("a pinned log does not say how to unpin:\n%s", got)
	}

	// And `a` is the way back to everything.
	press(m, 'a')
	if got := plain(m.hint()); !strings.Contains(got, "showing all processes") {
		t.Errorf("a did not go back to the merged log:\n%s", got)
	}
}

// TestAFinishedRunOffersNoActions: the supervisor is gone and what it watched is
// nobody's now, so there is nothing these keys could act on — and a key that
// cannot do anything is better absent than answered with a failure.
func TestAFinishedRunOffersNoActions(t *testing.T) {
	m, asked := boardWith(t, processRows(3), nil)
	m.Update(boardDoneMessage{err: nil})

	press(m, 'R')
	press(m, 'B')
	if *asked != "" {
		t.Errorf("a finished run asked the driver for %q", *asked)
	}
	if got := plain(m.hint()); strings.Contains(got, "[R 重启全部]") {
		t.Errorf("the buttons are still on offer after the run ended:\n%s", got)
	}
}
