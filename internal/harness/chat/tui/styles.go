// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"image/color"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
)

// Every colour and style below is assigned by initStyles(dark) so the whole
// theme can be regenerated for light or dark terminals at runtime (see
// setDarkMode). The default is a dark-first purple theme; light mode deepens
// the accent colours and flips body text for contrast on white backgrounds.
var (
	colorPrimary  color.Color
	colorMuted    color.Color
	colorGreen    color.Color
	colorRed      color.Color
	colorYellow   color.Color
	colorBotName  color.Color
	colorUsername color.Color

	// Structural colours (body text, borders, badge fills).
	bodyColor   color.Color
	borderColor color.Color
	errorFill   color.Color
	errorBadge  color.Color
	warnFill    color.Color
	warnBadge   color.Color
	warnText    color.Color

	titleStyle           lipgloss.Style
	mutedStyle           lipgloss.Style
	selectedConvStyle    lipgloss.Style
	normalConvStyle      lipgloss.Style
	unreadConvStyle      lipgloss.Style
	unreadBadge          lipgloss.Style
	senderBotStyle       lipgloss.Style
	senderUserStyle      lipgloss.Style
	senderSelfStyle      lipgloss.Style
	selfMarkerStyle      lipgloss.Style
	mentionBarStyle      lipgloss.Style
	timeStyle            lipgloss.Style
	promptStyle          lipgloss.Style
	errorStyle           lipgloss.Style
	successStyle         lipgloss.Style
	helpStyle            lipgloss.Style
	errorSourceStyle     lipgloss.Style
	dividerStyle         lipgloss.Style
	sectionHeaderStyle   lipgloss.Style
	inputStyle           lipgloss.Style
	searchHighlightStyle lipgloss.Style
	selectionStyle       lipgloss.Style
	searchPromptStyle    lipgloss.Style
	searchBoxStyle       lipgloss.Style
	focusedTitleStyle    lipgloss.Style
	errorBadgeStyle      lipgloss.Style
	errorBarStyle        lipgloss.Style
	warnBadgeStyle       lipgloss.Style
	warnBarStyle         lipgloss.Style

	// selfBubbleStyle frames the logged-in user's own messages as a
	// primary-coloured bubble (right-aligned by the message view). Self content
	// is plain text, so a background fill is safe — no embedded ANSI to corrupt.
	selfBubbleStyle lipgloss.Style
	// dateSepStyle renders the centered "── YYYY-MM-DD ──" day dividers.
	dateSepStyle lipgloss.Style
)

func init() {
	initStyles(true) // dark by default
}

// darkMode tracks the current theme; flipped by toggleTheme (Ctrl+T).
var darkMode = true

// toggleTheme flips between light and dark and regenerates every style.
func toggleTheme() {
	darkMode = !darkMode
	setDarkMode(darkMode)
}

// setDarkMode regenerates every style for a dark (true) or light (false)
// terminal. Styles are package-level vars read at render time, so reassigning
// them here takes effect on the next frame without touching callers.
func setDarkMode(dark bool) {
	initStyles(dark)
}

// detectInitialTheme probes the terminal's background colour and adopts the
// matching theme before the alternate screen is entered (so the query runs in
// normal terminal mode). It falls back to the current theme — dark by default —
// when the terminal does not answer the background-colour query.
func detectInitialTheme() {
	hasDark := lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
	if hasDark == darkMode {
		return
	}
	darkMode = hasDark
	setDarkMode(hasDark)
}

// plainMode disables all ANSI styling so the TUI degrades to plain text on
// terminals/environments that request no colour (NO_COLOR) or cannot render it
// (TERM=dumb). It is set once at startup.
var plainMode bool

func initPlainMode() {
	plainMode = os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb"
}

func initStyles(dark bool) {
	ld := lipgloss.LightDark(dark)

	colorPrimary = ld(lipgloss.Color("#6D28D9"), lipgloss.Color("#7C3AED")) // purple
	colorMuted = ld(lipgloss.Color("#6B7280"), lipgloss.Color("#6B7280"))   // gray
	colorGreen = ld(lipgloss.Color("#059669"), lipgloss.Color("#10B981"))
	colorRed = ld(lipgloss.Color("#DC2626"), lipgloss.Color("#EF4444"))
	colorYellow = ld(lipgloss.Color("#D97706"), lipgloss.Color("#F59E0B"))
	colorBotName = ld(lipgloss.Color("#2563EB"), lipgloss.Color("#60A5FA"))  // blue
	colorUsername = ld(lipgloss.Color("#059669"), lipgloss.Color("#34D399")) // emerald

	bodyColor = ld(lipgloss.Color("#1F2937"), lipgloss.Color("#E5E7EB"))
	borderColor = ld(lipgloss.Color("#9CA3AF"), lipgloss.Color("#6B7280"))
	errorFill = ld(lipgloss.Color("#DC2626"), lipgloss.Color("#DC2626"))
	errorBadge = ld(lipgloss.Color("#991B1B"), lipgloss.Color("#991B1B"))
	warnFill = ld(lipgloss.Color("#FDE68A"), lipgloss.Color("#FDE68A"))
	warnBadge = ld(lipgloss.Color("#FBBF24"), lipgloss.Color("#FBBF24"))
	warnText = ld(lipgloss.Color("#422006"), lipgloss.Color("#422006"))

	titleStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(colorPrimary)

	mutedStyle = lipgloss.NewStyle().
		Foreground(colorMuted)

	selectedConvStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(colorPrimary)

	normalConvStyle = lipgloss.NewStyle().
		Foreground(bodyColor)

	// unreadConvStyle renders conversations that have unread messages with an
	// orange title (the sole unread indicator — no dot is drawn).
	unreadConvStyle = lipgloss.NewStyle().
		Foreground(colorYellow).
		Bold(true)

	unreadBadge = lipgloss.NewStyle().
		Foreground(colorYellow).
		Bold(true)

	senderBotStyle = lipgloss.NewStyle().Foreground(colorBotName).Bold(true)
	senderUserStyle = lipgloss.NewStyle().Foreground(colorUsername).Bold(true)

	// senderSelfStyle marks the logged-in user's own messages.
	senderSelfStyle = lipgloss.NewStyle().Foreground(colorGreen).Bold(true)
	// selfMarkerStyle renders the subtle "‹me" marker after own sender names.
	selfMarkerStyle = lipgloss.NewStyle().Foreground(colorMuted)
	// mentionBarStyle renders the left bar on messages that @-mention the user.
	mentionBarStyle = lipgloss.NewStyle().Foreground(colorYellow).Bold(true)

	timeStyle = lipgloss.NewStyle().Foreground(colorMuted)
	promptStyle = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true)
	errorStyle = lipgloss.NewStyle().Foreground(colorRed)
	successStyle = lipgloss.NewStyle().Foreground(colorGreen)
	helpStyle = lipgloss.NewStyle().Foreground(colorMuted)
	errorSourceStyle = lipgloss.NewStyle().Foreground(colorYellow).Bold(true)

	dividerStyle = lipgloss.NewStyle().Foreground(borderColor)

	sectionHeaderStyle = lipgloss.NewStyle().
		Foreground(colorMuted).
		Bold(true)

	inputStyle = lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, false, false)

	// searchHighlightStyle highlights matched substrings in the message view.
	searchHighlightStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#111827")).
		Background(colorYellow)

	// selectionStyle highlights rows under an in-progress mouse drag-selection.
	selectionStyle = lipgloss.NewStyle().
		Background(ld(lipgloss.Color("#3A3A46"), lipgloss.Color("#E5E7EB")))

	// searchPromptStyle renders the inline search/filter query line.
	searchPromptStyle = lipgloss.NewStyle().
		Foreground(colorYellow).
		Bold(true)

	// searchBoxStyle frames the global search modal.
	searchBoxStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorPrimary).
		Padding(0, 1)

	// focusedTitleStyle marks the title of the panel that currently has focus.
	focusedTitleStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(colorPrimary)

	// Error / warning status bars: the whole line (badge + message) is filled
	// with a background. Colours are chosen for readable contrast — white on a
	// medium red for errors, dark text on a soft yellow for warnings — with the
	// badge a slightly deeper shade so it reads as a label without a hard edge.
	errorBadgeStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(errorBadge)
	errorBarStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(errorFill)
	warnBadgeStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(warnText).
		Background(warnBadge)
	warnBarStyle = lipgloss.NewStyle().
		Foreground(warnText).
		Background(warnFill)

	selfBubbleStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(colorPrimary).
		Padding(0, 1)

	dateSepStyle = lipgloss.NewStyle().
		Foreground(colorMuted).
		Faint(true)
}

// gradientDivider renders a horizontal rule whose colour blends from the
// primary accent into the bot-blue accent, using lipgloss.Blend1D (CIELAB
// interpolation). Used for panel dividers to soften the flat look.
func gradientDivider(width int) string {
	if width < 1 {
		return ""
	}
	colors := lipgloss.Blend1D(width, colorPrimary, colorBotName)
	var sb strings.Builder
	sb.Grow(width * 16)
	for _, c := range colors {
		sb.WriteString(lipgloss.NewStyle().Foreground(c).Render("─"))
	}
	return sb.String()
}
