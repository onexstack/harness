// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"strings"
	"testing"
	"time"
)

func TestParseWindowTakesTheUnitsGoDoesNotHave(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"1h":    time.Hour,
		"30m":   30 * time.Minute,
		"90s":   90 * time.Second,
		"500ms": 500 * time.Millisecond,
		"1h30m": 90 * time.Minute,
		"1d":    24 * time.Hour,
		"7d":    7 * 24 * time.Hour,
		"1w":    7 * 24 * time.Hour,
		"2d12h": 60 * time.Hour,
		"1w3d":  10 * 24 * time.Hour,
		"1.5d":  36 * time.Hour,
	} {
		got, err := parseWindow(in)
		if err != nil {
			t.Errorf("parseWindow(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("parseWindow(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestParseWindowRefusesWhatIsNotAWindow(t *testing.T) {
	for _, in := range []string{
		"", "0", "0h", "-1h", "1x", "abc", "5", "1h30", "1d2", "1h ", " ",
	} {
		if got, err := parseWindow(in); err == nil {
			t.Errorf("parseWindow(%q) = %s, want an error", in, got)
		}
	}
}

func TestAWindowIsTheBoundUnlessTailNarrowsIt(t *testing.T) {
	now := time.Now()

	got, err := logOptions(&Options{Since: "1h"}, false, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Max != -1 {
		t.Errorf("Max = %d; a window with no --tail should not be capped at the 50-line default", got.Max)
	}
	if want := now.Add(-time.Hour); !got.Since.Equal(want) {
		t.Errorf("Since = %s, want %s", got.Since, want)
	}

	narrow, err := logOptions(&Options{Since: "1h", Tail: 20}, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if narrow.Max != 20 {
		t.Errorf("an explicit --tail was ignored: Max = %d", narrow.Max)
	}
}

func TestWithoutAWindowTheTailIsTheBound(t *testing.T) {
	got, err := logOptions(&Options{Tail: 20, Errors: true}, false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.Max != 20 || !got.Since.IsZero() || !got.Errors {
		t.Errorf("logOptions = %+v", got)
	}
	// --tail 0 is still nothing, which is what it has always meant.
	zero, _ := logOptions(&Options{Tail: 0}, false, time.Now())
	if zero.Max != 0 {
		t.Errorf("--tail 0 = Max %d, want nothing", zero.Max)
	}
}

// TestAWindowCannotBeFollowed: the two are not a filter and a stream. A window
// bounds the past, and following appends the future to it, so a run that quietly
// followed unfiltered would look like it was working.
func TestAWindowCannotBeFollowed(t *testing.T) {
	_, err := logOptions(&Options{Since: "1h", Follow: true}, false, time.Now())
	if err == nil {
		t.Fatal("--since with --follow was accepted")
	}
	for _, want := range []string{"--since", "--follow"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %s: %v", want, err)
		}
	}

	// --error alongside --follow is fine: it filters a stream, and the line
	// writer holds a line back so that it can.
	if _, err := logOptions(&Options{Errors: true, Follow: true}, false, time.Now()); err != nil {
		t.Errorf("--error with --follow was refused: %v", err)
	}
}

// TestTheWindowIsParsedBeforeAnythingIsRead pins where the check sits: a typo in
// a window has to be reported as one, and not after a catalog has been read, a
// registry possibly written, or a failure to find a checkout. The command is run
// from a directory that is nobody's checkout, so anything reaching that far
// would report ErrNoRepo instead.
func TestTheWindowIsParsedBeforeAnythingIsRead(t *testing.T) {
	parent := buildTree(t)
	parent.SetArgs([]string{"logs", "--since", "nonsense", "agent"})

	err := parent.Execute()
	if err == nil {
		t.Fatal("a nonsense window was accepted")
	}
	if !strings.Contains(err.Error(), "window") {
		t.Errorf("the error is not about the window: %v", err)
	}
	if strings.Contains(err.Error(), "onex checkout") {
		t.Errorf("the scope was resolved before the flags were checked: %v", err)
	}
}
