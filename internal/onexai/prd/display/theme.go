// Package display provides styled console output for PRD commands using
// lipgloss v2. It centralizes color definitions and formatting functions
// so that all human-facing PRD output is visually consistent.
package display

import "charm.land/lipgloss/v2"

// plain disables all ANSI styling; Render returns text verbatim when set.
var plain bool

// SetPlain toggles plain (no-ANSI) output. Non-interactive callers (MCP tools,
// scripts, CI) set this so styled text carries no escape sequences and stays
// LLM-readable. Interactive terminals leave it off and keep colour.
func SetPlain(b bool) { plain = b }

// Render applies s to text, or returns text unchanged when plain mode is on.
// All human-facing PRD output must route through this (not s.Render directly)
// so it degrades to clean plain text when the caller is not a terminal.
func Render(s lipgloss.Style, text string) string {
	if plain {
		return text
	}
	return s.Render(text)
}

// Color palette — Dracula-like, consistent with shell/styles.go in this project.
var (
	Green    = lipgloss.Color("#50FA7B")
	Red      = lipgloss.Color("#FF5555")
	Yellow   = lipgloss.Color("#FFB86C")
	Purple   = lipgloss.Color("#BD93F9")
	Cyan     = lipgloss.Color("#8BE9FD")
	Orange   = lipgloss.Color("#FFB86C")
	White    = lipgloss.Color("#F8F8F2")
	Gray     = lipgloss.Color("#6272A4")
	DarkGray = lipgloss.Color("#44475A")
	Black    = lipgloss.Color("#282A36")
)

// --------------- tool-type styles ---------------

// BashStyle colours shell commands.
var BashStyle = lipgloss.NewStyle().Foreground(Cyan).Bold(true)

// ReadStyle colours file-read tool invocations.
var ReadStyle = lipgloss.NewStyle().Foreground(Purple)

// WriteStyle colours file-write tool invocations.
var WriteStyle = lipgloss.NewStyle().Foreground(Green)

// EditStyle colours file-edit tool invocations.
var EditStyle = lipgloss.NewStyle().Foreground(Yellow)

// TaskStyle colours Task / TodoWrite tool invocations.
var TaskStyle = lipgloss.NewStyle().Foreground(Orange)

// MCPToolStyle colours MCP tool invocations (mcp__ prefix).
var MCPToolStyle = lipgloss.NewStyle().Foreground(Purple)

// DefaultToolStyle colours any unrecognised tool invocation.
var DefaultToolStyle = lipgloss.NewStyle().Foreground(White)

// --------------- result / status styles ---------------

// ResultStyle colours tool-result output.
var ResultStyle = lipgloss.NewStyle().Foreground(Gray).Italic(true)

// SuccessStyle is used for done / success messages.
var SuccessStyle = lipgloss.NewStyle().Foreground(Green).Bold(true)

// ErrorStyle is used for error messages.
var ErrorStyle = lipgloss.NewStyle().Foreground(Red)

// WarnStyle is used for warnings.
var WarnStyle = lipgloss.NewStyle().Foreground(Yellow)

// MutedStyle is used for secondary / deemphasised text.
var MutedStyle = lipgloss.NewStyle().Foreground(Gray)

// InfoStyle is used for informational messages.
var InfoStyle = lipgloss.NewStyle().Foreground(Cyan)

// BoldStyle is white bold text.
var BoldStyle = lipgloss.NewStyle().Foreground(White).Bold(true)

// --------------- story-status styles ---------------

// StoryDoneStyle marks completed stories.
var StoryDoneStyle = lipgloss.NewStyle().Foreground(Green).Bold(true)

// StoryProgressStyle marks in-progress stories.
var StoryProgressStyle = lipgloss.NewStyle().Foreground(Yellow)

// StoryTodoStyle marks todo stories.
var StoryTodoStyle = lipgloss.NewStyle().Foreground(Gray)

// --------------- layout helpers ---------------

// BorderStyle is the border used for report boxes and headers.
var BorderStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(Gray)

// HorizontalRule returns a gray horizontal line of the given width.
func HorizontalRule(width int) string {
	return Render(lipgloss.NewStyle().Foreground(Gray), dots(width))
}

// ProgressBar returns a styled progress bar like "████████░░░░".
func ProgressBar(done, total int, barWidth int) string {
	if total == 0 {
		return ""
	}
	pct := float64(done) / float64(total)
	filled := int(pct * float64(barWidth))
	if filled > barWidth {
		filled = barWidth
	}
	empty := barWidth - filled

	filledBar := blocks(filled)
	emptyBar := dots(empty)

	return Render(lipgloss.NewStyle().Foreground(Green), filledBar) +
		Render(lipgloss.NewStyle().Foreground(DarkGray), emptyBar)
}

// --------------- helper rune builders ---------------

// blocks returns count copies of the █ character.
func blocks(count int) string {
	return repeatRune('█', count)
}

// dots returns count copies of the ░ character.
func dots(count int) string {
	return repeatRune('░', count)
}

// repeatRune returns count copies of r.
func repeatRune(r rune, count int) string {
	if count <= 0 {
		return ""
	}
	runes := make([]rune, count)
	for i := range runes {
		runes[i] = r
	}
	return string(runes)
}
