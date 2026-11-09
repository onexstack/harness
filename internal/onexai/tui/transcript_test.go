package tui

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRenderTranscript_ExpandsAssistantTextAndToolUse(t *testing.T) {
	lines := []string{
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Hello there"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/a/b.go"}}]}}`,
	}
	got := renderTranscript(lines, "")
	if !strings.Contains(got, "Hello there") {
		t.Errorf("assistant text missing: %q", got)
	}
	if !strings.Contains(got, "[tool]") || !strings.Contains(got, "Read") {
		t.Errorf("tool use not labelled: %q", got)
	}
	if !strings.Contains(got, "file_path") {
		t.Errorf("tool input not expanded: %q", got)
	}
}

func TestRenderTranscript_ShowsFullUntruncatedToolResult(t *testing.T) {
	long := "line one\nline two\n" + strings.Repeat("x", 500)
	lines := []string{
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tu_1","content":` +
			mustJSON(t, long) + `}]}}`,
	}
	got := renderTranscript(lines, "")
	if !strings.Contains(got, "line two") {
		t.Errorf("multi-line tool result mangled: %q", got)
	}
	if !strings.Contains(got, strings.Repeat("x", 500)) {
		t.Errorf("tool result truncated: %q", got)
	}
}

func TestRenderTranscript_PassesNonJSONVerbatim(t *testing.T) {
	got := renderTranscript([]string{"[stderr] some warning", "plain text"}, "")
	if !strings.Contains(got, "[stderr] some warning") || !strings.Contains(got, "plain text") {
		t.Errorf("non-JSON lines should pass through verbatim: %q", got)
	}
}

func TestRenderTranscript_FiltersOnRenderedText(t *testing.T) {
	lines := []string{
		`{"type":"assistant","message":{"content":[{"type":"text","text":"alpha"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"beta"}]}}`,
	}
	got := renderTranscript(lines, "ALPHA")
	if !strings.Contains(got, "alpha") || strings.Contains(got, "beta") {
		t.Errorf("filter should keep only matching lines: %q", got)
	}
}

func TestWrapLine_HangingIndent(t *testing.T) {
	if got := wrapLine("  abcdefgh", 6); got != "  abcd\n  efgh" {
		t.Errorf("wrapLine indent = %q", got)
	}
}

func TestWrapLine_HardWrapAtWidth(t *testing.T) {
	if got := wrapLine("1234567890", 4); got != "1234\n5678\n90" {
		t.Errorf("wrapLine width = %q", got)
	}
}

func TestWrapLine_ShortLineUnchanged(t *testing.T) {
	if got := wrapLine("hello world", 20); got != "hello world" {
		t.Errorf("wrapLine short = %q", got)
	}
}

func TestWrapTranscript_AppliesIndentPerLine(t *testing.T) {
	in := "      a very long tool result line that must wrap\n    abcdef"
	got := wrapTranscript(in, 20)
	if !strings.Contains(got, "\n      ") {
		t.Errorf("continuation should be indented: %q", got)
	}
}

// mustJSON marshals s to a JSON string for embedding in a stream-json line.
func mustJSON(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}
