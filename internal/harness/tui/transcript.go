package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	ansi "github.com/charmbracelet/x/ansi"
)

// renderTranscript converts raw stream-json transcript lines into a readable,
// full (untruncated) transcript akin to Claude Code's Ctrl+O expanded view:
// complete assistant text, complete tool input, and complete tool results.
// Non-JSON lines (e.g. captured stderr) pass through verbatim. Lines not
// containing filter (a case-insensitive substring) are dropped.
func renderTranscript(lines []string, filter string) string {
	filter = strings.ToLower(filter)
	var b strings.Builder
	for _, l := range lines {
		r := renderStreamLine(l)
		if r == "" {
			continue
		}
		if filter != "" && !strings.Contains(strings.ToLower(r), filter) {
			continue
		}
		b.WriteString(r)
		b.WriteByte('\n')
	}
	return b.String()
}

// renderStreamLine renders a single transcript line. A stream-json event is
// expanded to its readable form; any other line (stderr, partial JSON) is
// returned verbatim. It returns "" for noise events that carry no user-facing
// content.
func renderStreamLine(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}

	var evt struct {
		Type       string          `json:"type"`
		Subtype    string          `json:"subtype"`
		SessionID  string          `json:"session_id"`
		Model      string          `json:"model"`
		DurationMS int             `json:"duration_ms"`
		Message    json.RawMessage `json:"message"`
	}
	if err := json.Unmarshal([]byte(line), &evt); err != nil {
		return line // not JSON — surface verbatim
	}

	switch evt.Type {
	case "system":
		if evt.Subtype != "init" {
			return "" // commands_changed / plugin_install / … are noise
		}
		return fmt.Sprintf("%s session %s · model %s", mutedStyle.Render("[system]"), evt.SessionID, evt.Model)
	case "assistant":
		return renderAssistantBlocks(evt.Message)
	case "user":
		return renderToolResults(evt.Message)
	case "result":
		return renderResultLine(evt.Subtype, evt.DurationMS)
	default:
		return line // stream_event / control events — rare in -p mode
	}
}

// renderAssistantBlocks renders the content blocks of an assistant message.
func renderAssistantBlocks(raw json.RawMessage) string {
	var message struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}
	if json.Unmarshal(raw, &message) != nil {
		return ""
	}

	var out []string
	for _, b := range message.Content {
		switch b.Type {
		case "text":
			// harness:ignore code-quality-r04: blank-line detection in rendering
			if strings.TrimSpace(b.Text) != "" {
				out = append(out, indentText(b.Text, "  "))
			}
		case "tool_use":
			out = append(out, renderToolUse(b.Name, b.Input))
		}
	}
	return strings.Join(out, "\n")
}

// renderToolUse renders a tool_use block: a labelled tool name followed by the
// complete (pretty-printed) input.
func renderToolUse(name string, input json.RawMessage) string {
	var b strings.Builder
	b.WriteString(mutedStyle.Render("[tool]"))
	b.WriteString(" ")
	b.WriteString(activeStyle.Render(name))

	if len(input) > 0 {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, input, "    ", "  "); err == nil && pretty.Len() > 0 {
			b.WriteString("\n")
			b.WriteString(indentText(pretty.String(), "      "))
		}
	}
	return b.String()
}

// renderToolResults renders the tool_result blocks of a user message, showing
// the complete (untruncated) result content.
func renderToolResults(raw json.RawMessage) string {
	var message struct {
		Content []struct {
			Type      string `json:"type"`
			Content   string `json:"content"`
			ToolUseID string `json:"tool_use_id"`
		} `json:"content"`
	}
	if json.Unmarshal(raw, &message) != nil {
		return ""
	}

	var out []string
	for _, b := range message.Content {
		if b.Type != "tool_result" {
			continue
		}
		label := mutedStyle.Render("[tool_result]")
		if b.ToolUseID != "" {
			label += " " + mutedStyle.Render(b.ToolUseID)
		}
		// harness:ignore code-quality-r04: blank-line detection in rendering
		if strings.TrimSpace(b.Content) == "" {
			out = append(out, "    "+label)
			continue
		}
		out = append(out, "    "+label+"\n"+indentText(b.Content, "      "))
	}
	return strings.Join(out, "\n")
}

// renderResultLine renders a muted summary for the stream-json result event.
func renderResultLine(subtype string, durationMS int) string {
	if subtype == "" {
		subtype = "done"
	}
	if durationMS > 0 {
		return fmt.Sprintf("%s %s · %s", mutedStyle.Render("[result]"), subtype, formatDuration(durationMS))
	}
	return fmt.Sprintf("%s %s", mutedStyle.Render("[result]"), subtype)
}

// formatDuration renders a millisecond duration compactly (e.g. "12.3s").
func formatDuration(ms int) string {
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	return fmt.Sprintf("%.1fs", float64(ms)/1000)
}

// indentText prefixes every non-empty line of text with indent, so multi-line
// content stays nested under its label.
func indentText(text, indent string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		if lines[i] != "" {
			lines[i] = indent + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

// wrapTranscript soft-wraps already-rendered transcript text to width display
// columns, giving each wrapped line a hanging indent equal to its leading
// whitespace so continuation lines align under the first line's content.
func wrapTranscript(text string, width int) string {
	if width <= 0 {
		return text
	}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		out = append(out, wrapLine(line, width))
	}
	return strings.Join(out, "\n")
}

// wrapLine soft-wraps a single (possibly ANSI-styled) line to width display
// columns, preserving the line's leading indentation and re-applying it to each
// wrapped continuation so the content hangs under the first line. ansi.Hardwrap
// preserves ANSI escape codes and wide characters.
func wrapLine(line string, width int) string {
	if width <= 0 {
		return line
	}
	indent := leadingSpaces(line)
	subs := strings.Split(ansi.Hardwrap(line, width, false), "\n")
	for i := 1; i < len(subs); i++ {
		if subs[i] != "" {
			subs[i] = indent + subs[i]
		}
	}
	return strings.Join(subs, "\n")
}

// leadingSpaces returns the run of ASCII spaces at the start of s.
func leadingSpaces(s string) string {
	i := 0
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return s[:i]
}
