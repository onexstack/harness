package display

import (
	"image/color"
	"strings"
	"testing"
	"time"
)

func TestColorPalette(t *testing.T) {
	// Verify all palette colors are non-nil.
	colors := []color.Color{
		Green, Red, Yellow, Purple, Cyan, Orange,
		White, Gray, DarkGray, Black,
	}
	for i, c := range colors {
		if c == nil {
			t.Errorf("palette color %d is nil", i)
		}
	}
}

func TestFormatToolUse_Bash(t *testing.T) {
	res := FormatToolUse("Bash", map[string]interface{}{
		"command":     "go build ./...",
		"description": "Build the project",
	})
	if !strings.Contains(res, "$ go build") {
		t.Errorf("expected '$ go build' in output, got: %s", res)
	}
	if !strings.Contains(res, "Build the project") {
		t.Errorf("expected description in output, got: %s", res)
	}
}

func TestFormatToolUse_BashMultiline(t *testing.T) {
	res := FormatToolUse("Bash", map[string]interface{}{
		"command": "line1\nline2\nline3",
	})
	if !strings.Contains(res, "line1 [...]") {
		t.Errorf("expected first-line truncation for multi-line command, got: %s", res)
	}
	if strings.Contains(res, "line2") {
		t.Errorf("second line should not appear in output, got: %s", res)
	}
}

func TestFormatToolUse_BashNoCommand(t *testing.T) {
	res := FormatToolUse("Bash", map[string]interface{}{})
	if !strings.Contains(res, "<command>") {
		t.Errorf("expected '<command>' placeholder, got: %s", res)
	}
}

func TestFormatToolUse_Read(t *testing.T) {
	res := FormatToolUse("Read", map[string]interface{}{
		"file_path": "/path/to/prd.md",
	})
	if !strings.Contains(res, "[Read]") {
		t.Errorf("expected '[Read]' in output, got: %s", res)
	}
	if !strings.Contains(res, "prd.md") {
		t.Errorf("expected filename in output, got: %s", res)
	}
}

func TestFormatToolUse_ReadNoPath(t *testing.T) {
	res := FormatToolUse("Read", map[string]interface{}{})
	if !strings.Contains(res, "[Read]") {
		t.Errorf("expected '[Read]' in output, got: %s", res)
	}
}

func TestFormatToolUse_Write(t *testing.T) {
	res := FormatToolUse("Write", map[string]interface{}{
		"file_path": "/path/to/file.go",
	})
	if !strings.Contains(res, "[Write]") {
		t.Errorf("expected '[Write]' in output, got: %s", res)
	}
	if !strings.Contains(res, "file.go") {
		t.Errorf("expected filename in output, got: %s", res)
	}
}

func TestFormatToolUse_Edit(t *testing.T) {
	res := FormatToolUse("Edit", map[string]interface{}{
		"file_path": "/path/to/file.go",
	})
	if !strings.Contains(res, "[Edit]") {
		t.Errorf("expected '[Edit]' in output, got: %s", res)
	}
	if !strings.Contains(res, "file.go") {
		t.Errorf("expected filename in output, got: %s", res)
	}
}

func TestFormatToolUse_Task(t *testing.T) {
	res := FormatToolUse("Task", map[string]interface{}{})
	if !strings.Contains(res, "[Task]") {
		t.Errorf("expected '[Task]' in output, got: %s", res)
	}
}

func TestFormatToolUse_TodoWrite(t *testing.T) {
	res := FormatToolUse("TodoWrite", map[string]interface{}{})
	if !strings.Contains(res, "[TodoWrite]") {
		t.Errorf("expected '[TodoWrite]' in output, got: %s", res)
	}
}

func TestFormatToolUse_MCP(t *testing.T) {
	res := FormatToolUse("mcp__harness__convention_coding", map[string]interface{}{})
	if !strings.Contains(res, "[tool]") || !strings.Contains(res, "mcp__harness__convention_coding") {
		t.Errorf("expected '[tool] mcp__harness__convention_coding' in output, got: %s", res)
	}
}

func TestFormatToolUse_Generic(t *testing.T) {
	res := FormatToolUse("UnknownTool", map[string]interface{}{})
	if !strings.Contains(res, "[tool] UnknownTool") {
		t.Errorf("expected '[tool] UnknownTool' in output, got: %s", res)
	}
}

func TestFormatToolResult(t *testing.T) {
	res := FormatToolResult("Build succeeded\nmore details here")
	if !strings.Contains(res, "Build succeeded") {
		t.Errorf("expected first line in output, got: %s", res)
	}
	if strings.Contains(res, "more details") {
		t.Errorf("second line should not appear, got: %s", res)
	}
}

func TestFormatToolResult_Empty(t *testing.T) {
	res := FormatToolResult("")
	if res != "" {
		t.Errorf("expected empty string, got: %s", res)
	}
}

func TestFormatToolResult_Truncation(t *testing.T) {
	longLine := strings.Repeat("a", 200)
	res := FormatToolResult(longLine)
	if !strings.Contains(res, "...") {
		t.Errorf("expected truncation with '...', got: %s", res)
	}
}

func TestFormatToolResult_ToolUseError(t *testing.T) {
	res := FormatToolResult("<tool_use_error>Error: No such tool available: mcp__harness__convention_onexstack_reuse</tool_use_error>")
	if !strings.Contains(res, "✗") {
		t.Errorf("expected '✗' error marker, got: %s", res)
	}
	if !strings.Contains(res, "No such tool available: mcp__harness__convention_onexstack_reuse") {
		t.Errorf("expected error message, got: %s", res)
	}
	if strings.Contains(res, "→") {
		t.Errorf("error result should not use the '→' success marker, got: %s", res)
	}
	if strings.Contains(res, "Error:") {
		t.Errorf("leading 'Error:' should be stripped, got: %s", res)
	}
}

func TestFormatToolResult_MCPWrapper(t *testing.T) {
	res := FormatToolResult("[{'type': 'text', 'text': 'The specification documents have been processed...\n\n# Header'}]")
	if !strings.Contains(res, "The specification documents") {
		t.Errorf("expected extracted text, got: %s", res)
	}
	if strings.Contains(res, "{'type'") {
		t.Errorf("wrapper should be unwrapped, got: %s", res)
	}
	if strings.Contains(res, "# Header") {
		t.Errorf("only the first line should be shown, got: %s", res)
	}
}

func TestExtractToolUseError(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{"error", "<tool_use_error>Error: No such tool available: x</tool_use_error>", "No such tool available: x", true},
		{"no prefix", "No such tool available: x", "", false},
		{"empty", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := extractToolUseError(tt.in)
			if got != tt.want || ok != tt.ok {
				t.Errorf("extractToolUseError(%q) = (%q, %v), want (%q, %v)", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestExtractResultText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{"single-quoted", "[{'type': 'text', 'text': 'hello world'}]", "hello world", true},
		{"single-quoted apostrophe", "[{'type': 'text', 'text': 'don't panic'}]", "don't panic", true},
		{"json", `[{"type":"text","text":"hello\nworld"}]`, "hello\nworld", true},
		{"plain", "total 96\nsome output", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := extractResultText(tt.in)
			if got != tt.want || ok != tt.ok {
				t.Errorf("extractResultText(%q) = (%q, %v), want (%q, %v)", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestFormatText(t *testing.T) {
	short := FormatText("hello")
	if short != "hello" {
		t.Errorf("short text should be unchanged: %s", short)
	}

	longText := strings.Repeat("a", 300)
	result := FormatText(longText)
	if !strings.HasSuffix(result, "...") {
		t.Errorf("long text should end with '...': %s", result)
	}
}

func TestFormatIterHeader(t *testing.T) {
	res := FormatIterHeader(2, 5, "US-001", "Login Feature")
	if !strings.Contains(res, "Story 2/5") {
		t.Errorf("expected 'Story 2/5' in header: %s", res)
	}
	if !strings.Contains(res, "US-001") {
		t.Errorf("expected story ID in header: %s", res)
	}
	if !strings.Contains(res, "Login Feature") {
		t.Errorf("expected story title in header: %s", res)
	}
}

func TestFormatStoryComplete(t *testing.T) {
	res := FormatStoryComplete("US-001")
	if !strings.Contains(res, "US-001") {
		t.Errorf("expected story ID in output: %s", res)
	}
	if !strings.Contains(res, "complete") {
		t.Errorf("expected 'complete' in output: %s", res)
	}
}

func TestFormatStoryStats(t *testing.T) {
	res := FormatStoryStats(45*time.Second, 12000, 2900)
	if !strings.Contains(res, "45s") {
		t.Errorf("expected duration '45s' in output: %s", res)
	}
	if !strings.Contains(res, "14.9k tokens") {
		t.Errorf("expected total tokens in output: %s", res)
	}
	if !strings.Contains(res, "12.0k in / 2.9k out") {
		t.Errorf("expected in/out breakdown in output: %s", res)
	}
}

func TestFormatStoryStats_Empty(t *testing.T) {
	if res := FormatStoryStats(0, 0, 0); res != "" {
		t.Errorf("expected empty output for zero stats, got: %s", res)
	}
}

func TestFormatStoryStats_DurationOnly(t *testing.T) {
	res := FormatStoryStats(30*time.Second, 0, 0)
	if !strings.Contains(res, "30s") {
		t.Errorf("expected duration in output: %s", res)
	}
	if strings.Contains(res, "tokens") {
		t.Errorf("did not expect tokens in output when zero: %s", res)
	}
}

func TestFormatAllStoriesComplete(t *testing.T) {
	res := FormatAllStoriesComplete(3)
	if !strings.Contains(res, "All stories complete") {
		t.Errorf("expected completion message: %s", res)
	}
	if !strings.Contains(res, "3 iterations") {
		t.Errorf("expected iteration count: %s", res)
	}
}

func TestFormatMaxIterReached(t *testing.T) {
	res := FormatMaxIterReached(10)
	if !strings.Contains(res, "10") {
		t.Errorf("expected max iter count: %s", res)
	}
}

func TestFormatRetry(t *testing.T) {
	res := FormatRetry(2, 3, "5s")
	if !strings.Contains(res, "Retrying") {
		t.Errorf("expected 'Retrying' in output: %s", res)
	}
	if !strings.Contains(res, "2/3") {
		t.Errorf("expected attempt count: %s", res)
	}
	if !strings.Contains(res, "5s") {
		t.Errorf("expected delay: %s", res)
	}
}

func TestFormatDone(t *testing.T) {
	if !strings.Contains(FormatDone("US-001", "done"), "marked as done") {
		t.Errorf("expected done message for status 'done'")
	}
	if !strings.Contains(FormatDone("US-001", "in-progress"), "marked as in-progress") {
		t.Errorf("expected in-progress message for status 'in-progress'")
	}
	if !strings.Contains(FormatDone("US-001", "todo"), "marked as todo") {
		t.Errorf("expected todo message for status 'todo'")
	}
}

func TestFormatStepDone(t *testing.T) {
	res := FormatStepDone(3)
	if !strings.Contains(res, "Step 3") {
		t.Errorf("expected step number: %s", res)
	}
}

func TestFormatStepReset(t *testing.T) {
	res := FormatStepReset()
	if !strings.Contains(res, "reset") {
		t.Errorf("expected 'reset' in output: %s", res)
	}
}

func TestFormatInitCreated(t *testing.T) {
	res := FormatInitCreated("/tmp/prd.md")
	if !strings.Contains(res, "Created:") {
		t.Errorf("expected 'Created:' label: %s", res)
	}
	if !strings.Contains(res, "/tmp/prd.md") {
		t.Errorf("expected file path: %s", res)
	}
}

func TestFormatInitSkipped(t *testing.T) {
	res := FormatInitSkipped("/tmp/prd.md")
	if !strings.Contains(res, "Skipped") {
		t.Errorf("expected 'Skipped' label: %s", res)
	}
	if !strings.Contains(res, "/tmp/prd.md") {
		t.Errorf("expected file path: %s", res)
	}
}

func TestFormatInitReady(t *testing.T) {
	res := FormatInitReady("/tmp", "/tmp/prd.md")
	if !strings.Contains(res, "PRD workspace ready") {
		t.Errorf("expected ready message: %s", res)
	}
	if !strings.Contains(res, "harness prd run") {
		t.Errorf("expected run hint: %s", res)
	}
}

func TestFormatProgressAppended(t *testing.T) {
	res := FormatProgressAppended("US-001", "2026-01-15")
	if !strings.Contains(res, "US-001") {
		t.Errorf("expected story ID: %s", res)
	}
	if !strings.Contains(res, "2026-01-15") {
		t.Errorf("expected date: %s", res)
	}
}

func TestFormatPatternAppended(t *testing.T) {
	res := FormatPatternAppended("Handler funcs: func(c *gin.Context) error")
	if !strings.Contains(res, "Pattern appended") {
		t.Errorf("expected 'Pattern appended': %s", res)
	}
	if !strings.Contains(res, "Handler funcs") {
		t.Errorf("expected pattern content: %s", res)
	}
}

func TestFormatError(t *testing.T) {
	res := FormatError("something went wrong")
	if !strings.Contains(res, "something went wrong") {
		t.Errorf("expected error message: %s", res)
	}
}

func TestProgressBar(t *testing.T) {
	bar := ProgressBar(3, 5, 10)
	if len(bar) == 0 {
		t.Error("expected non-empty progress bar")
	}

	if bar2 := ProgressBar(0, 0, 10); bar2 != "" {
		t.Errorf("expected empty bar for 0 total, got: %s", bar2)
	}
}

func TestHorizontalRule(t *testing.T) {
	hr := HorizontalRule(20)
	if len(hr) == 0 {
		t.Error("expected non-empty horizontal rule")
	}
}

func TestTruncate(t *testing.T) {
	if s := truncate("hello", 10); s != "hello" {
		t.Errorf("short string should not be truncated: %s", s)
	}
	if s := truncate("hello world, this is long", 10); !strings.HasSuffix(s, "...") {
		t.Errorf("long string should be truncated with '...': %s", s)
	}
}

func TestFirstLine(t *testing.T) {
	if s := firstLine("hello\nworld", 100); s != "hello" {
		t.Errorf("expected first line: %s", s)
	}
	if s := firstLine("single line", 5); !strings.HasSuffix(s, "...") {
		t.Errorf("expected truncation for long single line: %s", s)
	}
}

func TestExtractString(t *testing.T) {
	m := map[string]interface{}{"key": "value", "num": 42}
	if s := extractString(m, "key"); s != "value" {
		t.Errorf("expected 'value', got: %s", s)
	}
	if s := extractString(m, "num"); s != "" {
		t.Errorf("expected empty for non-string value, got: %s", s)
	}
	if s := extractString(m, "missing"); s != "" {
		t.Errorf("expected empty for missing key, got: %s", s)
	}
}
