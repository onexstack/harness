// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"strings"
	"testing"
	"time"
)

// ring is a process's in-memory output, joined.
func (h *harness) ring(name string) string {
	return strings.Join(h.eng.Lines(name, 0), "\n")
}

// TestDisableAnsiColorsIsPerProcess: a service whose output is a wall of escape
// sequences is the reason the setting exists, and it belongs to that service
// rather than to the board — two processes may disagree about whether their
// output is legible raw.
func TestDisableAnsiColorsIsPerProcess(t *testing.T) {
	// Single-quoted YAML, so that `\033` reaches the shell as four characters
	// and printf — not the YAML reader — is what makes an escape of it.
	const noisy = "  port: none\n  command: 'printf \"\\033[31mred\\033[0m\\n\"; sleep 300'\n"
	h := newHarness(t, "alpha:\n  disable_ansi_colors: true\n"+noisy+
		"beta:\n"+noisy)

	h.start("alpha", "beta")
	// The file is the record and keeps the codes either way, so what it holds
	// says the process ran rather than what the ring holds.
	h.awaitLog("alpha", "\x1b[31m", 15*time.Second)
	h.awaitLog("beta", "\x1b[31m", 15*time.Second)

	h.await("alpha's ring to hold a stripped line", 10*time.Second, func() bool {
		return strings.Contains(h.ring("alpha"), "red")
	})
	if got := h.ring("alpha"); strings.Contains(got, "\x1b") {
		t.Errorf("alpha's output kept its escape sequences: %q", got)
	}
	h.await("beta's ring to hold the coloured line", 10*time.Second, func() bool {
		return strings.Contains(h.ring("beta"), "\x1b[31m")
	})
}

// TestTruncateLogForgetsThePreviousAttempt: a restart is where the interesting
// output begins, and a board that kept showing the attempt before it would be
// showing a run that is over. The file is deliberately not touched — it is the
// only account of why the restart happened.
//
// The attempts live a second each, and that is part of the test rather than the
// fixture: the output reaches memory through a follower that polls the file, so
// a process that died within the poll interval would be one whose lines were
// never read in the first place — which is a different thing from forgetting
// them.
func TestTruncateLogForgetsThePreviousAttempt(t *testing.T) {
	// Two identical processes failing forever, one of which forgets its output
	// each time. Having them side by side is what makes the assertion mean
	// something: the control proves the attempts really did produce output.
	failing := helperCmd + helperEnv("sleep-exit:1:1", `HARNESS_HELPER_SAY: attempt`) +
		"  port: none\n  restart: always\n  backoff_seconds: 0.1\n"
	h := newHarness(t, "forgetful:\n"+failing+"  truncate_log: true\n"+
		"keeping:\n"+failing)

	h.start("forgetful", "keeping")

	h.awaitSpawns(4, 30*time.Second)
	h.await("the kept ring to hold two attempts", 15*time.Second, func() bool {
		return strings.Count(h.ring("keeping"), "helper started") >= 2
	})

	if got := strings.Count(h.ring("forgetful"), "helper started"); got > 1 {
		t.Errorf("the forgetful process's ring holds %d attempts:\n%s", got, h.ring("forgetful"))
	}
	// The file is not what was truncated: both processes have full histories
	// there.
	if got := strings.Count(h.logContents("forgetful"), "helper started"); got < 2 {
		t.Errorf("the log file holds %d attempts, want the whole history", got)
	}
}

// TestTruncateLogThrowsAwayWhatIsRemembered: the runtime verb behind the
// setting. It reports whether there was anything to truncate, so a caller can
// tell a typo from a process whose output was already empty.
func TestTruncateLogThrowsAwayWhatIsRemembered(t *testing.T) {
	h := newHarness(t, `
alpha:
  port: none
  command: "echo one; sleep 300"
`)

	h.start("alpha")
	h.awaitLog("alpha", "one", 15*time.Second)
	h.await("alpha's ring to fill", 10*time.Second, func() bool {
		return strings.Contains(h.ring("alpha"), "one")
	})

	if !h.eng.TruncateLog("alpha") {
		t.Fatal("TruncateLog said there was no such process")
	}
	if got := h.ring("alpha"); got != "" {
		t.Errorf("ring after truncation = %q, want nothing", got)
	}
	if got := h.logContents("alpha"); !strings.Contains(got, "one") {
		t.Errorf("the file was truncated too:\n%s", got)
	}
	if h.eng.TruncateLog("nosuch") {
		t.Error("TruncateLog claimed to have truncated an unknown process")
	}
}

// TestALogLocationIsWhereTheProcessWrites: the setting is the exception, so it
// has to be honoured exactly — a path that looks like it works and does not
// would be worse than not having it.
func TestALogLocationIsWhereTheProcessWrites(t *testing.T) {
	h := newHarness(t, `
alpha:
  port: none
  command: "echo elsewhere"
  log_location: "logs/alpha.log"
`)

	if got, want := h.cfg.LogPath("test", "alpha"), h.dir+"/logs/alpha.log"; got != want {
		t.Fatalf("LogPath = %q, want %q", got, want)
	}
	h.start("alpha")

	// The supervisor writes a banner to whichever file it was told, and the
	// follower reads the same one back.
	h.awaitLog("alpha", "elsewhere", 15*time.Second)
	h.await("the engine to follow that file", 10*time.Second, func() bool {
		return strings.Contains(h.ring("alpha"), "elsewhere")
	})
}
