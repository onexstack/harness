// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// InputBox is the bottom-panel text input with / completion, readline shortcuts,
// command history, and CJK-aware display width calculation.
type InputBox struct {
	text     []rune // stored as runes for correct CJK/multi-byte handling
	cursor   int    // logical cursor position (rune index)
	width    int
	focused  bool     // true when this box has keyboard focus (drives the cursor marker)
	commands []string // available /command names for tab completion

	history []string // submitted text entries, oldest first
	histIdx int      // current history position; len(history) = "live editing"
	histTmp string   // saved live text while browsing history

	killRing []rune // Ctrl+K / Ctrl+U paste buffer
}

func newInputBox(commands []string) *InputBox {
	ib := &InputBox{commands: commands, focused: true}
	ib.histIdx = 0
	return ib
}

func (ib *InputBox) setSize(width int) {
	ib.width = width
}

// setFocused marks whether this box owns keyboard focus. When unfocused the
// cursor marker is hidden so it doesn't mislead while another panel is active.
func (ib *InputBox) setFocused(f bool) {
	ib.focused = f
}

func (ib *InputBox) setCommands(cmds []string) {
	ib.commands = cmds
}

// loadHistory seeds the history with previously persisted entries (oldest
// first), resetting the live-editing position to the newest.
func (ib *InputBox) loadHistory(entries []string) {
	if len(entries) == 0 {
		return
	}
	ib.history = append(ib.history, entries...)
	ib.histIdx = len(ib.history)
	ib.histTmp = ""
}

func (ib *InputBox) handleKey(msg tea.KeyPressMsg) {
	switch msg.String() {
	// ── Deletion ────────────────────────────────────────────────────────
	case "backspace", "ctrl+h":
		if ib.cursor > 0 {
			ib.text = append(ib.text[:ib.cursor-1], ib.text[ib.cursor:]...)
			ib.cursor--
		}
	case "delete", "ctrl+d":
		if ib.cursor < len(ib.text) {
			ib.text = append(ib.text[:ib.cursor], ib.text[ib.cursor+1:]...)
		}
	case "ctrl+w":
		// Delete word to the left; save to kill ring.
		i := ib.cursor
		for i > 0 && ib.text[i-1] == ' ' {
			i--
		}
		for i > 0 && ib.text[i-1] != ' ' {
			i--
		}
		ib.killRing = append([]rune{}, ib.text[i:ib.cursor]...)
		ib.text = append(ib.text[:i], ib.text[ib.cursor:]...)
		ib.cursor = i
	case "alt+d":
		// Delete word to the right; save to kill ring.
		j := ib.wordForward()
		ib.killRing = append([]rune{}, ib.text[ib.cursor:j]...)
		ib.text = append(ib.text[:ib.cursor], ib.text[j:]...)

	// ── Kill / Yank ─────────────────────────────────────────────────────
	case "ctrl+k":
		// Kill to end of line.
		ib.killRing = append([]rune{}, ib.text[ib.cursor:]...)
		ib.text = ib.text[:ib.cursor]
	case "ctrl+u":
		// Kill to beginning of line.
		ib.killRing = append([]rune{}, ib.text[:ib.cursor]...)
		ib.text = ib.text[ib.cursor:]
		ib.cursor = 0
	case "ctrl+y":
		if len(ib.killRing) > 0 {
			tmp := make([]rune, len(ib.text)+len(ib.killRing))
			copy(tmp, ib.text[:ib.cursor])
			copy(tmp[ib.cursor:], ib.killRing)
			copy(tmp[ib.cursor+len(ib.killRing):], ib.text[ib.cursor:])
			ib.text = tmp
			ib.cursor += len(ib.killRing)
		}

	// ── Cursor movement ─────────────────────────────────────────────────
	case "left":
		if ib.cursor > 0 {
			ib.cursor--
		}
	case "right":
		if ib.cursor < len(ib.text) {
			ib.cursor++
		}
	case "ctrl+a", "home":
		ib.cursor = 0
	case "ctrl+e", "end":
		ib.cursor = len(ib.text)
	case "alt+f", "alt+right":
		ib.cursor = ib.wordForward()
	case "alt+b", "alt+left":
		ib.cursor = ib.wordBackward()

	// ── History ─────────────────────────────────────────────────────────
	case "up", "ctrl+p":
		ib.historyUp()
	case "down", "ctrl+n":
		ib.historyDown()

	// ── Completion ──────────────────────────────────────────────────────
	case "tab":
		ib.complete()

	// ── Regular character(s) ─────────────────────────────────────────────
	default:
		// Bubble Tea v2: msg.Key().Text holds the literal character(s) for any
		// printable key press — including space (" ") and CJK/multi-rune
		// clusters. (msg.String() returns "space" for the spacebar, which is
		// why keying off it dropped spaces.) Text is empty for non-printable
		// keys (arrows, ctrl combos, …), so this naturally ignores them.
		if t := msg.Key().Text; t != "" {
			ib.insertString(t)
		}
	}
}

// insertString inserts s (may be multiple runes, e.g. a CJK cluster) at the
// cursor and advances the cursor past it.
func (ib *InputBox) insertString(s string) {
	r := []rune(s)
	if len(r) == 0 {
		return
	}
	tmp := make([]rune, 0, len(ib.text)+len(r))
	tmp = append(tmp, ib.text[:ib.cursor]...)
	tmp = append(tmp, r...)
	tmp = append(tmp, ib.text[ib.cursor:]...)
	ib.text = tmp
	ib.cursor += len(r)
}

// InsertText inserts arbitrary text (including newlines) at the cursor — used
// by paste and the external editor.
func (ib *InputBox) InsertText(s string) { ib.insertString(s) }

// InsertRune inserts a single rune (e.g. '\n' for Shift+Enter) at the cursor.
func (ib *InputBox) InsertRune(r rune) { ib.insertString(string(r)) }

// Cursor returns the current cursor position (rune index).
func (ib *InputBox) Cursor() int { return ib.cursor }

// Runes returns the input buffer as runes (read-only; do not mutate).
func (ib *InputBox) Runes() []rune { return ib.text }

// ReplaceToCursor replaces the text in [start, cursor) with s and moves the
// cursor to the end of the inserted text. Used to apply completions.
func (ib *InputBox) ReplaceToCursor(start int, s string) {
	if start < 0 {
		start = 0
	}
	if start > ib.cursor {
		start = ib.cursor
	}
	r := []rune(s)
	tmp := make([]rune, 0, start+len(r)+(len(ib.text)-ib.cursor))
	tmp = append(tmp, ib.text[:start]...)
	tmp = append(tmp, r...)
	tmp = append(tmp, ib.text[ib.cursor:]...)
	ib.text = tmp
	ib.cursor = start + len(r)
}

// wordForward returns the cursor position after moving forward one word.
func (ib *InputBox) wordForward() int {
	i := ib.cursor
	for i < len(ib.text) && ib.text[i] == ' ' {
		i++
	}
	for i < len(ib.text) && ib.text[i] != ' ' {
		i++
	}
	return i
}

// wordBackward returns the cursor position after moving backward one word.
func (ib *InputBox) wordBackward() int {
	i := ib.cursor
	for i > 0 && ib.text[i-1] == ' ' {
		i--
	}
	for i > 0 && ib.text[i-1] != ' ' {
		i--
	}
	return i
}

func (ib *InputBox) historyUp() {
	if len(ib.history) == 0 {
		return
	}
	if ib.histIdx == len(ib.history) {
		// Save current live text before entering history.
		ib.histTmp = string(ib.text)
	}
	if ib.histIdx > 0 {
		ib.histIdx--
	}
	entry := []rune(ib.history[ib.histIdx])
	ib.text = append([]rune{}, entry...)
	ib.cursor = len(ib.text)
}

func (ib *InputBox) historyDown() {
	if ib.histIdx >= len(ib.history) {
		return
	}
	ib.histIdx++
	if ib.histIdx == len(ib.history) {
		// Restore saved live text.
		ib.text = []rune(ib.histTmp)
	} else {
		entry := []rune(ib.history[ib.histIdx])
		ib.text = append([]rune{}, entry...)
	}
	ib.cursor = len(ib.text)
}

// pushHistory appends text to history (called by the model before Clear).
func (ib *InputBox) pushHistory(text string) {
	if text == "" {
		return
	}
	// Deduplicate: remove the same entry if already at the end.
	if n := len(ib.history); n > 0 && ib.history[n-1] == text {
		// already last — just reset index
	} else {
		ib.history = append(ib.history, text)
	}
	ib.histIdx = len(ib.history)
	ib.histTmp = ""
}

// complete performs / tab-completion.
func (ib *InputBox) complete() {
	text := string(ib.text)
	if !strings.HasPrefix(text, "/") {
		return
	}
	prefix := strings.TrimPrefix(text, "/")
	var matches []string
	for _, c := range ib.commands {
		if strings.HasPrefix(c, prefix) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 1 {
		newText := []rune("/" + matches[0] + " ")
		ib.text = newText
		ib.cursor = len(newText)
	}
}

// Text returns the current input text.
func (ib *InputBox) Text() string { return string(ib.text) }

// SetText replaces the input buffer and moves the cursor to the end.
func (ib *InputBox) SetText(s string) {
	ib.text = []rune(s)
	ib.cursor = len(ib.text)
}

// setCursorAtLineCol moves the cursor to the rune index nearest the given
// display position. visLine is the 0-based line within the visible window (the
// last maxInputLines lines of the buffer); col is the 0-based column within
// that line, already past the "> " / "  " prefix. Positions clamp to valid
// range; CJK double-width runes are accounted for via displayWidth.
func (ib *InputBox) setCursorAtLineCol(visLine, col int) {
	if len(ib.text) == 0 {
		ib.cursor = 0
		return
	}
	lines := strings.Split(string(ib.text), "\n")
	n := len(lines)

	// The rendered window keeps only the tail (last maxInputLines lines).
	scroll := 0
	if n > maxInputLines {
		scroll = n - maxInputLines
	}
	absLine := scroll + visLine
	if absLine < 0 {
		absLine = 0
	}
	if absLine >= n {
		absLine = n - 1
	}

	// Rune start index of absLine within ib.text.
	start := 0
	for i := 0; i < absLine; i++ {
		start += len([]rune(lines[i])) + 1 // +1 for '\n'
	}

	// Walk the line accumulating display width until col is reached.
	lineRunes := []rune(lines[absLine])
	if col <= 0 {
		ib.cursor = start
		return
	}
	acc := 0
	idx := 0
	for idx < len(lineRunes) {
		rw := runewidth.RuneWidth(lineRunes[idx])
		if acc+rw > col {
			break
		}
		acc += rw
		idx++
	}
	ib.cursor = start + idx
}

// Clear resets the input box.
func (ib *InputBox) Clear() {
	ib.text = ib.text[:0]
	ib.cursor = 0
}

// displayWidth returns the visible terminal width of the text up to rune index n,
// using go-runewidth to handle CJK double-width characters correctly.
func displayWidth(runes []rune, n int) int {
	w := 0
	for i := 0; i < n && i < len(runes); i++ {
		w += runewidth.RuneWidth(runes[i])
	}
	return w
}

// maxInputLines is the tallest the input box grows before it scrolls internally.
const maxInputLines = 6

// lineCount returns the number of text lines in the buffer (>=1).
func (ib *InputBox) lineCount() int {
	return strings.Count(string(ib.text), "\n") + 1
}

// displayLines returns the number of lines the input box will actually render
// (clamped to maxInputLines).
func (ib *InputBox) displayLines() int {
	n := ib.lineCount()
	if n > maxInputLines {
		return maxInputLines
	}
	return n
}

func (ib *InputBox) view() string {
	// Insert a block cursor marker at the cursor position when focused, then lay
	// out lines: the first line carries the "> " prompt, continuation lines are
	// indented to align under it. When unfocused the cursor marker is omitted.
	var b strings.Builder
	b.WriteString(string(ib.text[:ib.cursor]))
	if ib.focused {
		b.WriteString("█")
	}
	if ib.cursor < len(ib.text) {
		b.WriteString(string(ib.text[ib.cursor:]))
	}
	lines := strings.Split(b.String(), "\n")
	for i := range lines {
		if i == 0 {
			lines[i] = promptStyle.Render("> ") + lines[i]
		} else {
			lines[i] = "  " + lines[i]
		}
	}
	// Clamp to maxInputLines, keeping the tail (where the cursor usually is).
	if len(lines) > maxInputLines {
		lines = lines[len(lines)-maxInputLines:]
	}
	_ = displayWidth // available for future viewport clipping
	return strings.Join(lines, "\n")
}
