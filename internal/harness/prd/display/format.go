package display

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"code.feizaonet.com/ai/harness/internal/harness/prd"
)

// --------------- Tool-use formatting ---------------

// FormatToolUse returns a colour-coded, human-readable representation of a
// tool invocation.  It maps the tool name to an appropriate style and formats
// the arguments for display.
func FormatToolUse(name string, input map[string]interface{}) string {
	switch name {
	case "Bash":
		return formatBash(input)
	case "Read":
		return formatRead(name, input)
	case "Write", "Edit":
		return formatWrite(name, input)
	case "Task", "TodoWrite":
		return formatTask(name)
	default:
		return formatGeneric(name)
	}
}

func formatBash(input map[string]interface{}) string {
	cmd := extractString(input, "command")
	if cmd == "" {
		return Render(BashStyle, "  $ <command>") + "\n"
	}

	// Human plain output: show the full command, soft-wrapped with a hanging
	// indent so continuation lines align under the command (after "$ ").
	if wrapEnabled() {
		line := Render(BashStyle, "  $ "+wrapText(cmd, wrapWidth, "    "))
		if desc := extractString(input, "description"); desc != "" {
			line += Render(MutedStyle, "  # "+desc)
		}
		return line + "\n"
	}

	// Grab the first line only for multi-line commands.
	if idx := strings.IndexByte(cmd, '\n'); idx >= 0 {
		cmd = cmd[:idx] + " [...]"
	}
	cmd = truncate(cmd, 300)

	line := Render(BashStyle, "  $ "+cmd)
	if desc := extractString(input, "description"); desc != "" {
		line += Render(MutedStyle, "  # "+truncate(desc, 150))
	}
	return line + "\n"
}

func formatRead(name string, input map[string]interface{}) string {
	fp := extractString(input, "file_path")
	label := Render(ReadStyle, "  [Read]")
	if fp != "" {
		label += Render(ReadStyle, " "+filepath.Base(fp))
	}
	return label + "\n"
}

func formatWrite(name string, input map[string]interface{}) string {
	fp := extractString(input, "file_path")
	var line string
	switch name {
	case "Write":
		line = Render(WriteStyle, "  [Write]")
	case "Edit":
		line = Render(EditStyle, "  [Edit]")
	}
	if fp != "" {
		line += " " + filepath.Base(fp)
	}
	return lipgloss.NewStyle().Render(line) + "\n"
}

func formatTask(name string) string {
	return Render(TaskStyle, "  ["+name+"]") + "\n"
}

func formatGeneric(name string) string {
	// MCP tools follow the pattern "mcp__harness__command". Keep the raw name
	// but tag the type so the user can tell it is a tool call at a glance.
	if strings.HasPrefix(name, "mcp__") {
		return Render(MCPToolStyle, "  [tool] "+name) + "\n"
	}
	return Render(DefaultToolStyle, "  [tool] "+name) + "\n"
}

// --------------- Tool-result formatting ---------------

// FormatToolResult returns a styled, truncated representation of a tool
// result.  Only the first line is shown. Failed tool calls are rendered as a
// distinct error line; successful MCP work is unwrapped to its embedded text.
func FormatToolResult(content string) string {
	if content == "" {
		return ""
	}
	if message, ok := extractToolUseError(content); ok {
		return Render(ErrorStyle, "    ✗ "+message) + "\n"
	}

	text := content
	if t, ok := extractResultText(content); ok {
		text = t
	}

	// Human plain output: show the full result, soft-wrapped with a hanging
	// indent aligned under the "→ " marker.
	if wrapEnabled() {
		// harness:ignore code-quality-r04: blank-line detection in rendering
		if strings.TrimSpace(text) == "" {
			return ""
		}
		return Render(ResultStyle, "    → "+wrapText(text, wrapWidth, "      ")) + "\n"
	}

	first := firstLine(text, 300)
	if first == "" {
		return ""
	}
	return Render(ResultStyle, "    → "+first) + "\n"
}

// extractToolUseError strips the "<tool_use_error>…</tool_use_error>" marker
// and a leading "Error: " prefix, returning the human-readable failure message.
func extractToolUseError(content string) (string, bool) {
	const open = "<tool_use_error>"
	const close = "</tool_use_error>"

	c := strings.TrimSpace(content)
	if !strings.HasPrefix(c, open) || !strings.HasSuffix(c, close) {
		return "", false
	}
	message := strings.TrimSpace(c[len(open) : len(c)-len(close)])
	message = strings.TrimPrefix(message, "Error: ")
	return message, true
}

// extractResultText unwraps an MCP tool result whose payload is wrapped in a
// content-block list, returning the embedded text. Recognized shapes:
//
//	[{'type': 'text', 'text': '…'}]   single-quoted (one block)
//	[{"type":"text","text":"…"}]      JSON (one block)
//
// It returns ok=false when the content does not match, so callers fall back to
// the raw content (plain Bash/Read results pass through unchanged).
func extractResultText(content string) (string, bool) {
	c := strings.TrimSpace(content)

	// Single-quoted form — anchored on the exact wrapper so embedded
	// apostrophes inside the payload cannot confuse the extraction.
	const sp = "[{'type': 'text', 'text': '"
	const ss = "'}]"
	if strings.HasPrefix(c, sp) && strings.HasSuffix(c, ss) {
		return c[len(sp) : len(c)-len(ss)], true
	}

	// JSON form — scan for the "text" key value, honouring backslash escapes.
	if v, ok := extractJSONTextValue(c); ok {
		return v, true
	}
	return "", false
}

// extractJSONTextValue reads the string value of the first "text" key in a
// JSON content-block array, e.g. [{"type":"text","text":"…"}]. It returns
// ok=false when no quoted value follows the key.
func extractJSONTextValue(c string) (string, bool) {
	key := `"text"`
	i := strings.Index(c, key)
	if i < 0 {
		return "", false
	}
	rest := c[i+len(key):]
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return "", false
	}
	after := strings.TrimLeft(rest[colon+1:], " \t\r\n")
	if len(after) == 0 || after[0] != '"' {
		return "", false
	}
	return readJSONString(after)
}

// readJSONString decodes a JSON string starting at its opening quote (s[0]=='"'),
// honouring backslash escapes. ok reports whether a closing quote was found.
func readJSONString(s string) (string, bool) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte(s[i+1])
			}
			i++
			continue
		}
		if ch == '"' {
			return b.String(), true
		}
		b.WriteByte(ch)
	}
	return b.String(), false
}

// --------------- Text formatting ---------------

// FormatText returns readable text for display. In human plain output (wrapping
// enabled) it returns the full text soft-wrapped to the terminal width; in the
// TUI it truncates long text to keep the dashboard viewport tidy.
func FormatText(text string) string {
	if wrapEnabled() {
		return wrapText(text, wrapWidth, "")
	}
	maxLen := 400
	if len(text) <= maxLen {
		return text
	}
	return text[:maxLen] + "..."
}

// FormatTextStyled is like FormatText but applies muted styling.
func FormatTextStyled(text string) string {
	return Render(MutedStyle, FormatText(text))
}

// --------------- Iteration / progress formatting ---------------

// FormatIterHeader returns the banner printed at the start of each iteration.
func FormatIterHeader(iteration, maxIter int, storyID, title string) string {
	header := fmt.Sprintf("  Story %d/%d · %s: %s", iteration, maxIter, storyID, title)
	return Render(BoldStyle, header) + "\n"
}

// FormatStoryComplete returns the "story done" line after a successful
// iteration.
func FormatStoryComplete(storyID string) string {
	icon := Render(SuccessStyle, "✓")
	return icon + " " + Render(BoldStyle, storyID) + " " + Render(MutedStyle, "complete") + "\n"
}

// FormatStoryStats returns a muted per-story summary line showing the token
// consumption and wall-clock duration of a completed iteration. It returns ""
// when there is nothing to report (e.g. the agent stream did not carry a
// "result" event).
func FormatStoryStats(duration time.Duration, inputTokens, outputTokens int) string {
	if duration <= 0 && inputTokens <= 0 && outputTokens <= 0 {
		return ""
	}
	parts := make([]string, 0, 2)
	if duration > 0 {
		parts = append(parts, "⏱ "+duration.Round(time.Second).String())
	}
	if total := inputTokens + outputTokens; total > 0 {
		parts = append(parts, fmt.Sprintf("%s tokens (%s in / %s out)",
			humanizeCount(total), humanizeCount(inputTokens), humanizeCount(outputTokens)))
	}
	return Render(MutedStyle, "  "+strings.Join(parts, " · ")) + "\n"
}

// humanizeCount renders a count with a compact suffix (e.g. 12345 → "12.3k").
func humanizeCount(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%.1fk", float64(n)/1000)
}

// FormatAllStoriesComplete returns the message shown when every story is done.
func FormatAllStoriesComplete(iterations int) string {
	return Render(SuccessStyle, fmt.Sprintf("All stories complete! (%d iterations)", iterations)) + "\n"
}

// FormatMaxIterReached returns the message shown when the iteration limit is
// hit.
func FormatMaxIterReached(maxIter int) string {
	return Render(WarnStyle, fmt.Sprintf("Max iterations (%d) reached.", maxIter)) + "\n"
}

// FormatRetry returns the retry-notification line.
func FormatRetry(attempt, maxRetries int, delay string) string {
	return Render(WarnStyle, fmt.Sprintf("Retrying (%d/%d) after %s...", attempt, maxRetries, delay)) + "\n"
}

// --------------- Status / lifecycle messages ---------------

// FormatStopping returns "Stopping..." (shown on Ctrl-C).
func FormatStopping() string {
	return Render(WarnStyle, "Stopping... (will finish current iteration)") + "\n"
}

// FormatStopped returns "Stopped.".
func FormatStopped() string {
	return Render(MutedStyle, "Stopped.") + "\n"
}

// FormatStopResumeHint returns the hint shown after stopping.
func FormatStopResumeHint() string {
	return Render(MutedStyle, "Stopped. Use 'harness prd run' to resume.") + "\n"
}

// --------------- done command ---------------

// FormatDone returns a styled message for the "done" command output.
func FormatDone(storyID, status string) string {
	switch status {
	case "done":
		return Render(SuccessStyle, fmt.Sprintf("✓ %s marked as done (checkboxes flipped to [x])", storyID)) + "\n"
	case "in-progress":
		return Render(StoryProgressStyle, fmt.Sprintf("▶ %s marked as in-progress", storyID)) + "\n"
	default:
		return fmt.Sprintf("Story %s marked as %s\n", storyID, status)
	}
}

// --------------- step command ---------------

// FormatStepDone returns a styled message after marking a workflow step done.
func FormatStepDone(stepNum int) string {
	return Render(SuccessStyle, fmt.Sprintf("✓ Step %d marked as done", stepNum)) + "\n"
}

// FormatStepReset returns a styled message after resetting workflow steps.
func FormatStepReset() string {
	return Render(InfoStyle, "All workflow steps reset to unchecked") + "\n"
}

// --------------- init command ---------------

// FormatInitCreated returns a styled "Created: <path>" line.
func FormatInitCreated(path string) string {
	return "  " + Render(SuccessStyle, "✓") + " " + Render(BoldStyle, "Created:") + " " + path + "\n"
}

// FormatInitSkipped returns a styled "Skipped (already exists): <path>"
// line.
func FormatInitSkipped(path string) string {
	return "  " + Render(WarnStyle, "○") + " " + Render(BoldStyle, "Skipped (already exists):") + " " + path + "\n"
}

// FormatInitReady returns the closing message of the init command.
func FormatInitReady(output, prdPath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n  %s %s\n", Render(SuccessStyle, "✓"), Render(BoldStyle, "PRD workspace ready in "+output))
	fmt.Fprintf(&b, "  %s %s\n", Render(MutedStyle, "→"), Render(MutedStyle, "Edit prd.md to add your user stories, then run:"))
	fmt.Fprintf(&b, "    %s\n", Render(InfoStyle, "harness prd run "+prdPath))
	return b.String()
}

// --------------- progress command ---------------

// FormatProgressAppended returns a styled confirmation for --append / --pattern.
func FormatProgressAppended(storyID, date string) string {
	return Render(SuccessStyle, fmt.Sprintf("✓ Progress entry appended for %s (%s)", storyID, date)) + "\n"
}

// FormatPatternAppended returns a styled confirmation for --pattern.
func FormatPatternAppended(pattern string) string {
	return Render(SuccessStyle, fmt.Sprintf("✓ Pattern appended: %s", pattern)) + "\n"
}

// --------------- Error formatting ---------------

// FormatError returns a styled error line.
func FormatError(message string) string {
	return Render(ErrorStyle, "✗ "+message) + "\n"
}

// --------------- Final report ---------------

// FormatTranscriptPath returns a muted line pointing at the full on-disk agent
// transcript, so the user can find the raw log after the run ends.
func FormatTranscriptPath(path string) string {
	return Render(MutedStyle, "full transcript: "+path) + "\n"
}

// FormatFinalReport renders the PRD completion report as a styled block.
func FormatFinalReport(report *prd.Report) string {
	var b strings.Builder

	// Header block.
	b.WriteString("\n")
	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(Gray).
		Padding(0, 1)

	// Title line.
	title := Render(lipgloss.NewStyle().Foreground(White).Bold(true), fmt.Sprintf(
		"PRD: %s    %d/%d stories done", report.Project, report.Completed, report.TotalStories))

	// Progress bar.
	pctText := Render(lipgloss.NewStyle().Foreground(Gray),
		fmt.Sprintf("  %.0f%%", report.PercentDone))
	bar := ProgressBar(report.Completed, report.TotalStories, 30) + pctText

	// Stories table.
	var storyLines []string
	storyLines = append(storyLines, "") // blank separator
	for _, sr := range report.Stories {
		icon, style := storyIcon(sr.Status)
		statusStr := Render(style, sr.Status)
		line := fmt.Sprintf("  %s  %s  %s", icon, sr.Title, statusStr)
		if sr.Retries > 0 {
			line += Render(MutedStyle, fmt.Sprintf("  (%d retries)", sr.Retries))
		}
		storyLines = append(storyLines, line)
	}

	// Patterns.
	if len(report.Patterns) > 0 {
		storyLines = append(storyLines, "") // blank separator
		storyLines = append(storyLines, Render(MutedStyle, "Codebase Patterns:"))
		for _, p := range report.Patterns {
			storyLines = append(storyLines, Render(MutedStyle, "  • "+p))
		}
	}

	body := title + "\n" + bar + "\n" + strings.Join(storyLines, "\n")
	b.WriteString(Render(boxStyle, body))
	b.WriteString("\n")
	return b.String()
}

// --------------- storyIcon returns the icon and style for a story status. ---------------

func storyIcon(status string) (string, lipgloss.Style) {
	switch status {
	case "done":
		return Render(SuccessStyle, "✓"), StoryDoneStyle
	case "in-progress":
		return Render(StoryProgressStyle, "▶"), StoryProgressStyle
	default:
		return Render(MutedStyle, "○"), StoryTodoStyle
	}
}

// --------------- generic helpers ---------------

// truncate truncates a string to maxLen, appending "..." when truncated.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// firstLine returns the first line of content, truncated to maxLen.
func firstLine(content string, maxLen int) string {
	if idx := strings.IndexByte(content, '\n'); idx >= 0 {
		content = strings.TrimSpace(content[:idx])
	}
	if len(content) > maxLen {
		return content[:maxLen-3] + "..."
	}
	return strings.TrimSpace(content)
}

// extractString extracts a string value from a generic map.
func extractString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
