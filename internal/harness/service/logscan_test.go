// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// logFile writes a log and returns its path.
func logFile(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "svc.log")
	body := strings.Join(lines, "\n")
	if len(lines) > 0 {
		body += "\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// tail runs a query and returns what it wrote.
func tail(t *testing.T, path string, opts LogOptions) string {
	t.Helper()
	var got bytes.Buffer
	if err := TailFiltered(path, opts, &got); err != nil {
		t.Fatalf("TailFiltered: %v", err)
	}
	return got.String()
}

// The shapes these logs are actually written in, one line each.
const (
	lineLogrusText = `time="2026-10-15 09:21:35" level=ERROR message="orders failed" count=3`
	lineLogrusJSON = `{"time":"2026-10-15T09:22:05.660638+08:00","level":"ERROR","message":"orders failed"}`
	lineSlogText   = `time=2026-10-15T09:22:05.660638+08:00 level=ERROR msg="orders failed"`
	lineKlog       = `E1015 09:22:05.123456    1234 order.go:42] orders failed`
	lineBareWord   = `2026/10/15 09:22:05 ERROR orders failed`
	lineInfo       = `time="2026-10-15 09:22:05" level=INFO message="all good"`
	lineBanner     = `WARNING: proto: file "auth.proto" is already registered`
)

func TestErrorsAreRecognizedInEveryShapeTheseLogsUse(t *testing.T) {
	path := logFile(t, lineLogrusText, lineLogrusJSON, lineSlogText, lineKlog, lineBareWord, lineInfo, lineBanner)

	got := tail(t, path, LogOptions{Max: -1, Errors: true})
	for _, want := range []string{lineLogrusText, lineLogrusJSON, lineSlogText, lineKlog, lineBareWord} {
		if !strings.Contains(got, want) {
			t.Errorf("--error dropped a real error line:\n%s", want)
		}
	}
	if strings.Contains(got, lineInfo) {
		t.Error("--error kept an INFO line")
	}
	if strings.Contains(got, "WARNING: proto") {
		t.Error("--error kept the startup banner, which declares no level")
	}
}

func TestErrorsAreNotFooledByTheWordInABody(t *testing.T) {
	// Each of these is a real shape: a message that talks about a level, a
	// logged error string on a line that is not an error, and a truncated JSON
	// entry whose level had not been written yet.
	for _, line := range []string{
		`time="2026-10-15 09:22:05" level=DEBUG message="level=ERROR and error=boom"`,
		`{"time":"2026-10-15T09:22:05+08:00","level":"INFO","message":"request handled","error":"context canceled"}`,
		`{"time":"2026-10-15T09:22:05+08:00","level":"INFO","message":"level","detail":"ERROR"}`,
		`2026/10/15 09:22:05 INFO finished error=<nil>`,
	} {
		path := logFile(t, line)
		if got := tail(t, path, LogOptions{Max: -1, Errors: true}); got != "" {
			t.Errorf("--error kept a line that is not an error:\n  line: %s\n  got:  %s", line, got)
		}
	}
}

func TestAWarningIsNotAnError(t *testing.T) {
	path := logFile(t,
		`time="2026-10-15 09:22:05" level=warn message="slow"`,
		`{"time":"2026-10-15T09:22:05+08:00","level":"WARN","message":"slow"}`,
		`W1015 09:22:05.123456    1234 order.go:42] slow`,
		`2026/10/15 09:22:05 WARN registry: configuration ignored`,
	)
	if got := tail(t, path, LogOptions{Max: -1, Errors: true}); got != "" {
		t.Errorf("--error kept warnings: %s", got)
	}
}

func TestAPanicBlockIsKept(t *testing.T) {
	// None of these lines carries a level, because no logger wrote them — and
	// the panic line is the whole reason someone typed --error.
	path := logFile(t,
		`time="2026-10-15 09:22:05" level=INFO message="working"`,
		`time="2026-10-15 09:22:06" level=ERROR message="unhandled"`,
		`panic: runtime error: invalid memory address or nil pointer dereference`,
		`goroutine 1 [running]:`,
		"\tmain.main()",
		"\t\t/app/main.go:42 +0x1a",
	)

	got := tail(t, path, LogOptions{Max: -1, Errors: true})
	for _, want := range []string{"unhandled", "panic:", "goroutine 1 [running]:", "\tmain.main()"} {
		if !strings.Contains(got, want) {
			t.Errorf("--error dropped %q from the crash:\n%s", want, got)
		}
	}
	if strings.Contains(got, "working") {
		t.Error("--error kept an INFO line from before the crash")
	}
}

func TestTailCountsWhatIsShownAndNotWhatIsRead(t *testing.T) {
	lines := []string{}
	for i := 0; i < 100; i++ {
		lines = append(lines, fmt.Sprintf(`time="2026-10-15 09:00:00" level=INFO message="noise %d"`, i))
		if i%10 == 0 {
			lines = append(lines, fmt.Sprintf(`time="2026-10-15 09:00:00" level=ERROR message="error %d"`, i))
		}
	}
	got := tail(t, logFile(t, lines...), LogOptions{Max: 2, Errors: true})

	if n := strings.Count(got, "\n"); n != 2 {
		t.Fatalf("--tail 2 --error printed %d lines:\n%s", n, got)
	}
	// The last two errors, which are the two that were found first going back.
	if !strings.Contains(got, "error 90") || !strings.Contains(got, "error 80") {
		t.Errorf("--tail 2 --error did not print the last two errors:\n%s", got)
	}
}

func TestSinceKeepsOnlyTheWindow(t *testing.T) {
	now := time.Now()
	stamp := func(d time.Duration) string {
		return now.Add(d).Format("2006-01-02 15:04:05")
	}
	path := logFile(t,
		fmt.Sprintf(`time="%s" level=INFO message="two hours old"`, stamp(-2*time.Hour)),
		fmt.Sprintf(`time="%s" level=INFO message="three minutes old"`, stamp(-3*time.Minute)),
		fmt.Sprintf(`time="%s" level=INFO message="just now"`, stamp(0)),
	)

	got := tail(t, path, LogOptions{Max: -1, Since: now.Add(-time.Hour)})
	if strings.Contains(got, "two hours old") {
		t.Error("--since kept a line from outside the window")
	}
	// The layout carries no zone, so this also pins that it was read as the
	// local clock. Read as UTC on a +08:00 machine, every line here would sit
	// eight hours in the future and all three would come out.
	for _, want := range []string{"three minutes old", "just now"} {
		if !strings.Contains(got, want) {
			t.Errorf("--since dropped %q:\n%s", want, got)
		}
	}
}

func TestSinceStopsAtTheCutoffButNotOnALineItCannotRead(t *testing.T) {
	now := time.Now()
	stamp := func(d time.Duration) string {
		return now.Add(d).Format("2006-01-02 15:04:05")
	}
	path := logFile(t,
		fmt.Sprintf(`time="%s" level=INFO message="ancient"`, stamp(-9*time.Hour)),
		// A second banner, in the middle: a log a second process appends to has
		// one, and it carries no timestamp at all.
		`WARNING: proto: file "auth.proto" is already registered`,
		`2026/10/15 00:09:43 maxprocs: Leaving GOMAXPROCS=18`,
		fmt.Sprintf(`time="%s" level=ERROR message="recent"`, stamp(-30*time.Second)),
	)

	got := tail(t, path, LogOptions{Max: -1, Since: now.Add(-time.Hour)})
	if !strings.Contains(got, "recent") {
		t.Fatalf("the scan stopped at a line it could not read:\n%s", got)
	}
	if strings.Contains(got, "ancient") {
		t.Errorf("--since kept an old line:\n%s", got)
	}
}

func TestTheAnswerDoesNotDependOnWhereTheChunkBoundariesFall(t *testing.T) {
	// The interesting line is moved across the 64 KiB boundary one byte at a
	// time. A reader that discards the partial line at the left of its buffer
	// passes for most of these and fails for the rest, which is the bug this
	// sweep is for.
	const chunk = 64 * 1024
	for shift := 0; shift < 512; shift++ {
		path := filepath.Join(t.TempDir(), "svc.log")
		body := strings.Repeat("x", chunk+shift) + "\n" +
			`time="2026-10-15 09:22:05" level=INFO message="noise"` + "\n" +
			`time="2026-10-15 09:22:06" level=ERROR message="found it"` + "\n"
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}

		got := tail(t, path, LogOptions{Max: 1, Errors: true})
		if !strings.Contains(got, "found it") || strings.Count(got, "\n") != 1 {
			t.Fatalf("shift %d: --tail 1 --error = %q", shift, got)
		}
	}
}

func TestALineLongerThanAChunkComesOutWhole(t *testing.T) {
	long := `time="2026-10-15 09:22:05" level=ERROR message="` + strings.Repeat("y", 200*1024) + `"`
	path := logFile(t, long, lineInfo)

	got := tail(t, path, LogOptions{Max: 1, Errors: true})
	if strings.Count(got, "\n") != 1 || !strings.HasSuffix(strings.TrimRight(got, "\n"), `"`) {
		t.Fatalf("a line spanning several chunks came out as %d bytes ending %q", len(got), got[max(0, len(got)-20):])
	}
	if !strings.Contains(got, long) {
		t.Error("the long line came out damaged")
	}
}

func TestUnfilteredTailIsUnchanged(t *testing.T) {
	path := logFile(t, "a", "b", "c")
	for _, tc := range []struct {
		n    int
		want string
	}{
		{0, ""},
		{2, "b\nc\n"},
		{9, "a\nb\nc\n"},
	} {
		var got bytes.Buffer
		if err := TailFile(path, tc.n, &got); err != nil {
			t.Fatal(err)
		}
		if got.String() != tc.want {
			t.Errorf("TailFile(%d) = %q, want %q", tc.n, got.String(), tc.want)
		}
	}
}

func TestLineWriterHoldsALineUntilItIsFinished(t *testing.T) {
	var out bytes.Buffer
	fw := &lineFilterWriter{opts: LogOptions{Errors: true}, w: &out}

	// Half an error is not an error yet, and judging it would be judging
	// something else entirely.
	if _, err := fw.Write([]byte(`time="2026-10-15 09:22:05" level=ERR`)); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("bytes were emitted before the line ended: %q", out.String())
	}

	if _, err := fw.Write([]byte("OR message=\"found it\"\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "found it") {
		t.Fatalf("the finished line was not emitted: %q", out.String())
	}

	// A line the stream ends without a newline after is still a line.
	out.Reset()
	if _, err := fw.Write([]byte(`time="2026-10-15 09:22:05" level=ERROR message="last"`)); err != nil {
		t.Fatal(err)
	}
	if err := fw.Flush(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "last") {
		t.Errorf("the last line, which had no newline, was dropped: %q", out.String())
	}
}

func TestLineWriterForgetsWhatBelongedToAReplacedFile(t *testing.T) {
	var out bytes.Buffer
	fw := &lineFilterWriter{opts: LogOptions{Errors: true}, w: &out}

	if _, err := fw.Write([]byte(`time="2026-10-15 09:22:05" level=ERROR message="from the old`)); err != nil {
		t.Fatal(err)
	}
	fw.Reset()
	if _, err := fw.Write([]byte(`time="2026-10-15 09:22:05" level=INFO message="from the new one"` + "\n")); err != nil {
		t.Fatal(err)
	}
	if err := fw.Flush(); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("a line the old file never finished was carried into the new one: %q", out.String())
	}
}

func TestKlogStampsResolveToTheYearOfTheWindow(t *testing.T) {
	// klog prints the year only on the line that first needs it, so the lines
	// that leave it out are the ones in the same year as the line before them.
	// The near end of the window is what that year is.
	ref := time.Date(2026, 10, 15, 12, 0, 0, 0, time.Local)
	got, ok := lineTime(`E1015 09:22:05.123456    1234 order.go:42] failed`, ref)
	if !ok {
		t.Fatal("a klog timestamp was not read at all")
	}
	if want := time.Date(2026, 10, 15, 9, 22, 5, 123456000, time.Local); !got.Equal(want) {
		t.Errorf("stamp = %s, want %s", got, want)
	}

	// And the form klog switches to once the year has changed under it.
	got, ok = lineTime(`E20250115 09:22:05.123456    1234 order.go:42] failed`, ref)
	if !ok || got.Year() != 2025 {
		t.Errorf("the long form read as %s (ok=%v)", got, ok)
	}
}

func TestAKlogWindowSpanningNewYearReadsTheOldYearRight(t *testing.T) {
	// A window that begins in January, over a log whose December lines carry no
	// year: read against the window's own year they would land eleven months in
	// the future and be shown by a --since they are outside of.
	cutoff := time.Date(2026, 1, 2, 0, 0, 0, 0, time.Local)
	line := `E1231 23:30:00.000000    1234 order.go:42] failed`

	got, ok := lineTime(line, cutoff)
	if !ok {
		t.Fatal("a klog timestamp was not read")
	}
	if got.Year() != 2025 {
		t.Errorf("a 31 December line read as %s, want the year that just ended", got)
	}
	if !got.Before(cutoff) {
		t.Errorf("the line reads as inside a window it is two days older than: %s", got)
	}
}

func TestAServiceWithNoRowCannotClaimTheOldLogPath(t *testing.T) {
	// <log_dir>/<name>.log is a path every namespace shared, so its existence
	// is not evidence of whose log it is. The state row is.
	dir := t.TempDir()
	old := filepath.Join(dir, "agent.log")
	if err := os.WriteFile(old, []byte("time=\"x\" level=INFO message=\"someone's\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{
		BinDir:    filepath.Join(dir, "bin"),
		ConfigDir: filepath.Join(dir, "configs"),
		LogDir:    dir,
		Processes: map[string]*Process{"agent": {Bin: "fake", Port: "listen"}},
		order:     []string{"agent"},
		stderr:    io.Discard,
	}

	for _, tc := range []struct {
		name string
		row  *store.LocalService
		want bool
	}{
		{"the row says this namespace wrote it", &store.LocalService{Name: "agent", LogPath: old}, true},
		{"the row says it wrote somewhere else", &store.LocalService{Name: "agent", LogPath: filepath.Join(dir, "ns", "agent.log")}, false},
		{"no row at all", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := map[string]*store.LocalService{}
			if tc.row != nil {
				rows["agent"] = tc.row
			}
			r := NewRuntime(Options{
				Config: cfg, Out: io.Discard, ErrOut: io.Discard,
				Namespace: "harness",
				Store:     &memStore{rows: rows},
			})
			got, legacy := r.readLogPath("agent")
			if legacy != tc.want {
				t.Errorf("readLogPath = (%q, %v), want legacy=%v", got, legacy, tc.want)
			}
		})
	}
}

func TestFollowingHandsOverTheLastLineWhenItIsStopped(t *testing.T) {
	// The filter holds a line until it is finished, so stopping has to be a
	// place it can hand one over rather than a place the process dies where it
	// stands. This is the path a Ctrl-C takes.
	path := logFile(t, "")
	var out syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- FollowFiltered(ctx, path, LogOptions{Errors: true}, &out) }()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// A follow seeks to the end of the file when it opens, so a write that
	// lands before that is one it deliberately never sees. Writing until one is
	// seen is how this stops depending on which of the two went first; the
	// repeats are the same complete line, and the assertion is that it arrived.
	whole := `time="2026-10-15 09:22:05" level=ERROR message="whole"`
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "whole") {
		if time.Now().After(deadline) {
			t.Fatal("the stream never saw a write")
		}
		if _, err := f.WriteString(whole + "\n"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(followTick)
	}

	// Now one the writer has not finished, which is the line stopping has to
	// account for. No newline, so nothing about it is judged yet.
	if _, err := f.WriteString(`time="2026-10-15 09:22:06" level=ERROR message="held"`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * followTick)
	if strings.Contains(out.String(), "held") {
		t.Fatal("an unfinished line was written out before it was finished")
	}
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("FollowFiltered: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("FollowFiltered did not return when it was cancelled")
	}
	if !strings.Contains(out.String(), "held") {
		t.Errorf("the unfinished line was lost when the stream was stopped: %q", out.String())
	}
}

// syncBuffer is a writer the test can read while the follow goroutine writes.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
