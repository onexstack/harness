package display

import (
	"strings"
	"testing"
)

// TestPlainModeStripsANSI verifies that when plain mode is on, the styled
// formatters return plain text with no ANSI escape sequences (the LLM-readable
// contract for MCP / piped output).
func TestPlainModeStripsANSI(t *testing.T) {
	SetPlain(true)
	defer SetPlain(false)

	samples := []string{
		FormatDone("US-001", "done"),
		FormatStepDone(2),
		FormatStepReset(),
		FormatProgressAppended("US-001", "2026-08-26"),
		FormatPatternAppended("handler funcs"),
		FormatError("boom"),
		FormatStoryComplete("US-001"),
		HorizontalRule(20),
		ProgressBar(3, 5, 10),
	}

	for _, s := range samples {
		if strings.Contains(s, "\x1b") {
			t.Errorf("plain-mode output contains ANSI escape: %q", s)
		}
	}
}

// TestColoredModeKeepsANSI is a sanity check that colour is preserved when plain
// mode is off (interactive terminals).
func TestColoredModeKeepsANSI(t *testing.T) {
	SetPlain(false)

	if got := FormatError("boom"); !strings.Contains(got, "\x1b") {
		t.Errorf("colored output should contain ANSI escapes, got %q", got)
	}
}
