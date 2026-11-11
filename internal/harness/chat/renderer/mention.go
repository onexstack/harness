// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package renderer

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
)

var (
	styleMention = lipgloss.NewStyle().Foreground(lipgloss.Color("#F59E0B")).Bold(true)
	reMention    = regexp.MustCompile(`@\w+`)
)

// HighlightMentions is an exported helper for use in plain (non-Markdown)
// messages that should still have @mentions highlighted.
func HighlightMentions(s string) string {
	return highlightMentions(s)
}

// highlightMentions replaces @word tokens with a styled version. Safe to run
// on plain text only — it does not understand ANSI escape sequences.
func highlightMentions(s string) string {
	return reMention.ReplaceAllStringFunc(s, func(m string) string {
		return styleMention.Render(m)
	})
}

// highlightMentionsANSI applies @mention highlighting to an ANSI-styled string
// (e.g. glamour output) without corrupting escape sequences. It walks the input
// splitting it into SGR runs and visible-text segments, and only applies the
// mention style inside visible-text segments.
func highlightMentionsANSI(s string) string {
	if !strings.ContainsRune(s, '@') {
		return s
	}
	runes := []rune(s)
	n := len(runes)
	var b strings.Builder
	b.Grow(len(s) + 32)

	i := 0
	for i < n {
		if runes[i] == '\x1b' {
			// Skip the whole escape sequence up to and including its final byte.
			j := i + 1
			for j < n && !isEscFinal(runes[j]) {
				j++
			}
			if j < n {
				j++
			}
			b.WriteString(string(runes[i:j]))
			i = j
			continue
		}
		// Accumulate visible text up to the next escape sequence.
		start := i
		for i < n && runes[i] != '\x1b' {
			i++
		}
		b.WriteString(highlightMentions(string(runes[start:i])))
	}
	return b.String()
}

// isEscFinal reports whether r terminates an ANSI control sequence (the final
// byte is in the range 0x40–0x7E, i.e. @..~).
func isEscFinal(r rune) bool {
	return r >= 0x40 && r <= 0x7e
}
