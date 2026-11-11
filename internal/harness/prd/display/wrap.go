package display

import (
	"os"
	"strings"

	ansi "github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
)

// defaultWrapWidth is used when the terminal width cannot be detected (e.g.
// stdout is redirected to a pipe or file).
const defaultWrapWidth = 100

// wrapWidth is the soft-wrap target for human plain output. It is 0 (disabled)
// by default; the plain output path sets it to the terminal width so long lines
// wrap instead of being truncated. The TUI and machine paths leave it 0.
var wrapWidth int

// SetWrapWidth enables soft-wrapping of long human output at the given width.
// A value <= 0 disables wrapping (the TUI and machine-output defaults).
func SetWrapWidth(w int) { wrapWidth = w }

// wrapEnabled reports whether the current mode soft-wraps long lines: human
// plain output (colored, on a terminal) wraps; TUI and machine output do not.
func wrapEnabled() bool { return !plain && wrapWidth > 0 }

// TerminalWidth returns the width of the terminal attached to stdout, falling
// back to defaultWrapWidth when stdout is not a terminal or the size is unknown.
func TerminalWidth() int {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 {
		return defaultWrapWidth
	}
	return w
}

// wrapText soft-wraps plain text to width columns, prefixing every continuation
// line with indent so wrapped content stays aligned under the first line's
// content (a hanging indent). It is display-width aware (CJK-safe) via
// ansi.Hardwrap, and preserves any existing newlines in text.
func wrapText(text string, width int, indent string) string {
	if width <= 0 {
		return text
	}
	limit := width - ansi.StringWidth(indent)
	if limit <= 0 {
		return text
	}

	var out []string
	for _, line := range strings.Split(text, "\n") {
		for i, sub := range strings.Split(ansi.Hardwrap(line, limit, false), "\n") {
			if i == 0 {
				out = append(out, sub)
			} else {
				out = append(out, indent+sub)
			}
		}
	}
	return strings.Join(out, "\n")
}
