package shell

import (
	"charm.land/lipgloss/v2"
)

// Color palette.
var (
	Green     = lipgloss.Color("#50FA7B")
	Red       = lipgloss.Color("#FF5555")
	Yellow    = lipgloss.Color("#FFB86C")
	Purple    = lipgloss.Color("#BD93F9")
	Cyan      = lipgloss.Color("#8BE9FD")
	White     = lipgloss.Color("#F8F8F2")
	DarkGray  = lipgloss.Color("#44475A")
	FaintGray = lipgloss.Color("#6272A4")
	Black     = lipgloss.Color("#282A36")
)

var (
	PromptStyle = lipgloss.NewStyle().Foreground(Green).Bold(true)
	ErrorStyle  = lipgloss.NewStyle().Foreground(Red)
	InfoStyle   = lipgloss.NewStyle().Foreground(Cyan)
	MutedStyle  = lipgloss.NewStyle().Foreground(FaintGray)
	BoldStyle   = lipgloss.NewStyle().Foreground(White).Bold(true)

	// Completion rendering.
	CompSelectedStyle = lipgloss.NewStyle().Foreground(Black).Background(Green)
	CompNormalStyle   = lipgloss.NewStyle().Foreground(White)
	CompDescStyle     = lipgloss.NewStyle().Foreground(FaintGray)

	// Cursor is a green block on black text.
	CursorStyle = lipgloss.NewStyle().Background(Green).Foreground(Black)
)

// repeat returns a string of count copies of s.
func repeat(s string, count int) string {
	if count <= 0 {
		return ""
	}
	result := make([]byte, 0, len(s)*count)
	for i := 0; i < count; i++ {
		result = append(result, s...)
	}
	return string(result)
}
