// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestTheBoardSaysWhichProcessesArePaused: paused is not one of the states — the
// process is Running and stays Running — so the row has to say it, or a service
// that is deliberately stopped looks like one that is serving.
func TestTheBoardSaysWhichProcessesArePaused(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{
		{ID: "agent", Port: 8188, State: "Running", Ready: true, Paused: true},
		{ID: "media", Port: 8185, State: "Running", Ready: true},
	}, nil)

	// The other process has to be on the screen for its word to be counted, and
	// the list is where the processes other than the selected one live.
	press(m, ' ')
	got := render(m)
	if !strings.Contains(got, "paused") {
		t.Errorf("the board does not say a process is paused:\n%s", got)
	}
	if strings.Count(got, "ready") != 1 {
		t.Errorf("the paused process is also shown as ready:\n%s", got)
	}
}

// TestTheBoardMentionsAProcessThatHasGoneQuiet: "ready" and "hung" are the same
// row without this, and telling them apart is the whole reason to look.
func TestTheBoardMentionsAProcessThatHasGoneQuiet(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{
		{ID: "agent", State: "Running", Ready: true, Silent: "3m0s"},
		{ID: "media", State: "Running", Ready: true},
	}, nil)

	got := render(m)
	if !strings.Contains(got, "no output for 3m0s") {
		t.Errorf("the board does not mention the silence:\n%s", got)
	}
	if n := strings.Count(got, "no output"); n != 1 {
		t.Errorf("the silence is mentioned %d times, want once:\n%s", n, got)
	}
}

// TestTheTotalsAreShownUnderTheTitle: they are about the project, and the line
// under the title is where the project's own facts go.
func TestTheTotalsAreShownUnderTheTitle(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{{ID: "agent", State: "Running"}}, nil)
	m.apply(BoardMessage{Kind: "stats", Line: "1/1 running · 128 MiB · 4% cpu"})

	got := render(m)
	if !strings.Contains(got, "1/1 running · 128 MiB · 4% cpu") {
		t.Errorf("the totals are not on the board:\n%s", got)
	}
}

// TestPauseAsksForTheOppositeOfWhatTheRowSays: one key, one question, and the
// row already says which answer is in force.
func TestPauseAsksForTheOppositeOfWhatTheRowSays(t *testing.T) {
	running, asked := boardWith(t, []BoardRow{{ID: "agent", State: "Running"}}, nil)
	press(running, 'p')
	if *asked != "agent pause" {
		t.Errorf("p on a running process asked for %q", *asked)
	}

	paused, askedAgain := boardWith(t, []BoardRow{{ID: "agent", State: "Running", Paused: true}}, nil)
	press(paused, 'p')
	if *askedAgain != "agent unpause" {
		t.Errorf("p on a paused process asked for %q", *askedAgain)
	}
}

// TestTheSignalDialogSendsTheSignalUnderTheCursor: the dialog's whole job is to
// get from "I want to signal this" to a named signal without a person having to
// remember which signals exist.
func TestTheSignalDialogSendsTheSignalUnderTheCursor(t *testing.T) {
	m, asked := boardWith(t, []BoardRow{{ID: "agent", State: "Running"}}, func(o *BoardOptions) {
		o.Signals = []string{"SIGTERM", "SIGUSR1", "SIGKILL"}
	})

	press(m, 'x')
	if got := render(m); !strings.Contains(got, "SIGUSR1") {
		t.Fatalf("the dialog does not list the signals:\n%s", got)
	}

	// Down to SIGUSR1 and send it.
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if *asked != "agent signal:SIGUSR1" {
		t.Errorf("the dialog asked for %q, want agent signal:SIGUSR1", *asked)
	}
	// And it closes: a dialog that stayed up would be one somebody has to
	// dismiss before they can see what happened.
	if got := render(m); strings.Contains(got, "SIGKILL") {
		t.Errorf("the dialog is still up after sending:\n%s", got)
	}
}

// TestTheInfoPaneIsWhatTheDriverGaveIt: the board has no catalog, so the pane is
// exactly the lines it was handed — and a line with no value is not drawn.
func TestTheInfoPaneIsWhatTheDriverGaveIt(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{{ID: "agent", State: "Running"}}, func(o *BoardOptions) {
		o.Info = func(string) []InfoLine {
			return []InfoLine{
				{Label: "描述", Value: "LLM 网关"},
				{Label: "端口", Value: "8188"},
				// A label no other part of the frame spells: the selection row
				// says 空格 ("space"), and a label of 空 ("empty") would be found
				// there instead of in the pane being asserted about.
				{Label: "空值", Value: ""},
			}
		}
	})

	press(m, 'i')
	got := render(m)
	for _, want := range []string{"LLM 网关", "8188"} {
		if !strings.Contains(got, want) {
			t.Errorf("the info pane does not show %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "空值") {
		t.Errorf("a line with no value was drawn:\n%s", got)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := render(m); strings.Contains(got, "LLM 网关") {
		t.Errorf("the info pane stayed up after esc:\n%s", got)
	}
}

// TestTheTreePaneFoldsAndUnfolds: the shape of a startup is what the pane is
// for, and a project with twelve services needs to be able to put a branch away.
func TestTheTreePaneFoldsAndUnfolds(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{
		{ID: "db", State: "Running"},
		{ID: "api", State: "Running"},
		{ID: "web", State: "Pending"},
	}, func(o *BoardOptions) {
		o.Dependents = func() []GraphNode {
			return []GraphNode{
				{Name: "db", State: "Running"},
				{Name: "api", State: "Running", Waits: []string{"db"}},
				{Name: "web", State: "Pending", Waits: []string{"api"}},
			}
		}
	})

	press(m, 't')
	got := render(m)
	for _, want := range []string{"db", "api", "web"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the tree does not show %q:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "▾") {
		t.Errorf("nothing looks foldable:\n%s", got)
	}

	// Fold db: api and web go away with it. The process list is folded away at
	// the same time — it is behind the space bar now, and the selection row is
	// the only process drawn outside this pane — so a name left on the screen is
	// one the tree is showing.
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got = render(m)
	if strings.Count(got, "web") != 0 {
		t.Errorf("folding db left web in the tree as well as the list:\n%s", got)
	}
	if !strings.Contains(got, "▸") {
		t.Errorf("the fold mark did not change:\n%s", got)
	}

	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := render(m); strings.Count(got, "web") != 1 {
		t.Errorf("unfolding db did not bring web back:\n%s", got)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := render(m); strings.Contains(got, "▾") {
		t.Errorf("the tree stayed up after esc:\n%s", got)
	}
}

// TestTheGraphPaneIsOnlyOfferedWhenThereIsOne: a key that opens an empty pane is
// worse than a key that is not there, so a project with no dependencies leaves
// the pane closed.
func TestTheGraphPaneIsOnlyOfferedWhenThereIsOne(t *testing.T) {
	m, _ := boardWith(t, []BoardRow{{ID: "agent", State: "Running"}}, nil)
	press(m, 't')
	if m.view != viewLog {
		t.Error("t opened a dependency pane with no graph to draw")
	}
}
