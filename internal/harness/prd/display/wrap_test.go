package display

import (
	"strings"
	"testing"
)

func TestWrapTextIndent(t *testing.T) {
	// width 6 with a 2-space indent leaves 4 columns of content per line.
	got := wrapText("abcdefghij", 6, "  ")
	lines := strings.Split(got, "\n")
	if len(lines) < 3 {
		t.Fatalf("expected wrapping into >=3 lines, got %q", got)
	}
	if lines[0] != "abcd" {
		t.Errorf("first line = %q, want %q", lines[0], "abcd")
	}
	for i := 1; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "  ") {
			t.Errorf("continuation line %d missing hanging indent: %q", i, lines[i])
		}
	}
}

func TestWrapTextShortUnchanged(t *testing.T) {
	if got := wrapText("short", 80, "  "); got != "short" {
		t.Errorf("short text should be unchanged, got %q", got)
	}
}

func TestFormatTextWrapsInsteadOfTruncates(t *testing.T) {
	SetWrapWidth(30)
	defer SetWrapWidth(0)

	long := strings.Repeat("a", 120)
	got := FormatText(long)
	if strings.Contains(got, "...") {
		t.Errorf("wrap mode must not truncate with '...': %q", got)
	}
	if !strings.Contains(got, "\n") {
		t.Errorf("wrap mode should soft-wrap long text, got %q", got)
	}
}

func TestFormatTextTruncatesWhenWrapDisabled(t *testing.T) {
	// Default: wrapWidth == 0 (TUI/machine mode) keeps the existing truncation.
	if got := FormatText(strings.Repeat("a", 300)); !strings.HasSuffix(got, "...") {
		t.Errorf("expected truncation when wrap is disabled, got %q", got)
	}
}

func TestFormatBashWrapsInPlainMode(t *testing.T) {
	SetWrapWidth(40)
	defer SetWrapWidth(0)

	res := FormatToolUse("Bash", map[string]interface{}{
		"command": strings.Repeat("x", 100),
	})
	if strings.Contains(res, "[...]") {
		t.Errorf("wrap mode should keep the full command: %q", res)
	}
	if strings.Contains(res, "...") {
		t.Errorf("wrap mode should not truncate the command: %q", res)
	}
}
