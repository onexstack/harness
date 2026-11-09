package tui

import (
	"strings"
	"sync"
)

// LogView is a bounded, thread-safe in-memory transcript of raw subprocess
// output (e.g. the claude agent's stream-json lines and stderr). Producers
// append lines from any goroutine; the TUI reads it to render the Ctrl+O raw
// overlay.
type LogView struct {
	mu    sync.Mutex
	lines []string
	max   int
}

// NewLogView returns a LogView retaining at most max lines (max <= 0 means
// unbounded).
func NewLogView(max int) *LogView {
	return &LogView{max: max}
}

// Write implements io.Writer: it appends p as one or more lines, splitting on
// '\n' and dropping blank lines. It always returns len(p) and a nil error.
func (v *LogView) Write(p []byte) (int, error) {
	for _, line := range strings.Split(string(p), "\n") {
		v.Append(line)
	}
	return len(p), nil
}

// Append records a single line, trimming a trailing "\r\n". Blank lines are
// ignored to keep the transcript compact.
func (v *LogView) Append(line string) {
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	v.mu.Lock()
	v.lines = append(v.lines, line)
	if v.max > 0 && len(v.lines) > v.max {
		v.lines = append([]string(nil), v.lines[len(v.lines)-v.max:]...)
	}
	v.mu.Unlock()
}

// Clear forgets everything recorded so far, keeping the bound. It is what a
// supervisor's "this process's output was thrown away" needs: a pane that kept
// showing lines the supervisor no longer has would be showing a copy of
// something that is gone, and would disagree with anything else reading the same
// source.
func (v *LogView) Clear() {
	v.mu.Lock()
	v.lines = nil
	v.mu.Unlock()
}

// String returns the transcript as newline-joined text.
func (v *LogView) String() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return strings.Join(v.lines, "\n")
}

// Lines returns a copy of the transcript as a slice of lines.
func (v *LogView) Lines() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]string(nil), v.lines...)
}
