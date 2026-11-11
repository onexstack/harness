// Package tui provides shared bubbletea UI scaffolding for harness commands.
//
// It centralises the spinner + step-list, scrollable pager, and live-dashboard
// models used by the prd command tree. Each model renders to stderr so the
// machine-readable payload can stay clean on stdout (the same contract the
// `harness review` command already follows).
package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// A small self-contained palette so this package has no dependency on the prd
// display package (and therefore no import cycle).
var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7C3AED"))
	activeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#7C3AED"))
	doneStyle   = lipgloss.NewStyle()
	failStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#DC2626"))
	checkStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#059669"))
	warnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#F59E0B"))
	mutedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280"))
	boldStyle   = lipgloss.NewStyle().Bold(true)
)

// hintLine renders a muted one-line keyboard-shortcut hint. Each part is a
// short "key action" fragment; they are joined with " · " and rendered muted.
func hintLine(parts ...string) string {
	return mutedStyle.Render(strings.Join(parts, " · "))
}
