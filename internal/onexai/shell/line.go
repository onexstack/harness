package shell

import (
	"strings"
	"unicode"

	"charm.land/bubbletea/v2"
)

// lineEditor is a readline-style single-line editor with UI-completion.
// All text operations are []rune-based for correct Unicode handling.
type lineEditor struct {
	text   []rune
	cursor int

	history     *History
	savedInput  []rune
	historyMode bool

	getCompletions    func(string) []CompletionItem
	completions       []CompletionItem
	showComp          bool
	compIdx           int
	suppressAutoApply bool

	width int
}

func newLineEditor(history *History, getCompletions func(string) []CompletionItem) *lineEditor {
	return &lineEditor{
		history:        history,
		getCompletions: getCompletions,
		width:          80,
	}
}

// --- Public API ---

func (l *lineEditor) SetWidth(w int)       { l.width = w }
func (l *lineEditor) Text() string         { return string(l.text) }
func (l *lineEditor) HasCompletions() bool { return l.showComp && len(l.completions) > 0 }
func (l *lineEditor) CompletionCount() int { return len(l.completions) }

func (l *lineEditor) SetText(s string) {
	l.text = []rune(s)
	l.cursor = len(l.text)
}

func (l *lineEditor) Clear() {
	l.text = nil
	l.cursor = 0
	l.showComp = false
	l.completions = nil
	l.compIdx = 0
	l.suppressAutoApply = false
	l.history.Reset()
	l.historyMode = false
}

// --- Key handling dispatch ---

func (l *lineEditor) Update(msg tea.KeyPressMsg) tea.Cmd {
	if l.HasCompletions() {
		return l.updateCompletions(msg)
	}
	cmd := l.updateNormal(msg)
	if cmd != nil {
		return cmd
	}
	return l.maybeAutoComplete()
}

func (l *lineEditor) updateCompletions(msg tea.KeyPressMsg) tea.Cmd {
	kt, _ := classifyKey(msg)
	switch kt {
	case kTab:
		l.cycleCompletion()
	case kShiftTab:
		l.reverseCycleCompletion()
	case kUp:
		l.moveCompletionUp()
	case kDown:
		l.moveCompletionDown()
	case kEnter:
		return l.applyCompletion()
	case kEsc:
		l.closeCompletions()
	default:
		// User started editing while completions are showing.
		// Close the popup, process the edit, then re-trigger.
		// Only suppress auto-apply for destructive edits (backspace,
		// delete, word/line deletes) — they would otherwise undo
		// the user's explicit deletion. For printable characters
		// the user is refining the search, so auto-apply is wanted.
		l.closeCompletions()
		l.updateNormal(msg)
		if isDestructiveKey(kt) {
			l.suppressAutoApply = true
		}
		return l.triggerCompletion()
	}
	return nil
}

// isDestructiveKey reports whether a key removes text from the input.
// After such keys, single-match auto-apply is suppressed to avoid
// undoing the user's deletion.
func isDestructiveKey(kt int) bool {
	return kt == kBackspace || kt == kDelete ||
		kt == kCtrlW || kt == kCtrlU || kt == kCtrlK
}

func (l *lineEditor) updateNormal(msg tea.KeyPressMsg) tea.Cmd {
	kt, r := classifyKey(msg)
	switch kt {
	case kLeft:
		l.moveCursorLeft()
	case kRight:
		l.moveCursorRight()
	case kHome, kCtrlA:
		l.cursorToHome()
	case kEnd, kCtrlE:
		l.cursorToEnd()
	case kBackspace:
		l.deleteBefore()
	case kDelete:
		l.deleteAfter()
	case kCtrlW:
		l.deleteWordBefore()
	case kCtrlU:
		l.deleteToStart()
	case kCtrlK:
		l.deleteToEnd()
	case kUp:
		l.historyPrev()
	case kDown:
		l.historyNext()
	case kTab:
		return l.triggerCompletion()
	case kEnter:
		return nil
	case kEsc:
		l.Clear()
	case kPrintable:
		l.insert(r)
	}
	return nil
}

// maybeAutoComplete triggers completions whenever the input starts with "/".
// This gives real-time filtering: typing "/cre" shows commands matching "cre".
func (l *lineEditor) maybeAutoComplete() tea.Cmd {
	input := string(l.text)
	if strings.HasPrefix(input, "/") {
		return l.triggerCompletion()
	}
	// Not a command — dismiss any open completions.
	l.closeCompletions()
	return nil
}

// --- Cursor ---

func (l *lineEditor) moveCursorLeft() {
	if l.cursor > 0 {
		l.cursor--
	}
}
func (l *lineEditor) moveCursorRight() {
	if l.cursor < len(l.text) {
		l.cursor++
	}
}
func (l *lineEditor) cursorToHome() { l.cursor = 0 }
func (l *lineEditor) cursorToEnd()  { l.cursor = len(l.text) }

// --- Insert / Delete (rune-based) ---

func (l *lineEditor) insert(r rune) {
	l.text = append(l.text, 0)
	copy(l.text[l.cursor+1:], l.text[l.cursor:])
	l.text[l.cursor] = r
	l.cursor++
}

func (l *lineEditor) deleteBefore() {
	if l.cursor <= 0 {
		return
	}
	copy(l.text[l.cursor-1:], l.text[l.cursor:])
	l.text = l.text[:len(l.text)-1]
	l.cursor--
}

func (l *lineEditor) deleteAfter() {
	if l.cursor >= len(l.text) {
		return
	}
	copy(l.text[l.cursor:], l.text[l.cursor+1:])
	l.text = l.text[:len(l.text)-1]
}

func (l *lineEditor) deleteWordBefore() {
	for l.cursor > 0 && unicode.IsSpace(l.text[l.cursor-1]) {
		l.deleteBefore()
	}
	for l.cursor > 0 && !unicode.IsSpace(l.text[l.cursor-1]) {
		l.deleteBefore()
	}
}

func (l *lineEditor) deleteToStart() {
	n := l.cursor
	copy(l.text, l.text[n:])
	l.text = l.text[:len(l.text)-n]
	l.cursor = 0
}

func (l *lineEditor) deleteToEnd() {
	l.text = l.text[:l.cursor]
}

// --- History ---

func (l *lineEditor) historyPrev() {
	if !l.historyMode {
		l.savedInput = append([]rune(nil), l.text...)
		l.historyMode = true
	}
	entry := l.history.Prev()
	if entry != "" {
		l.SetText(entry)
	}
}

func (l *lineEditor) historyNext() {
	if !l.historyMode {
		return
	}
	entry := l.history.Next()
	if entry != "" {
		l.SetText(entry)
	} else {
		l.SetText(string(l.savedInput))
		l.historyMode = false
	}
}

// --- Completion ---

func (l *lineEditor) triggerCompletion() tea.Cmd {
	input := string(l.text)
	query := strings.TrimPrefix(input, "/")
	// Do NOT trim trailing spaces — they are semantically significant for
	// completion. A trailing space signals that the user has finished typing a
	// token and wants to see all possible completions for the next level
	// (passed as an explicit empty-string argument to cobra's __complete).

	items := l.getCompletions(query)
	if len(items) == 0 {
		l.closeCompletions()
		return nil
	}

	// Auto-apply a single match when the user is typing a partial prefix
	// (e.g., "create we" → fill in "create webserver").
	// Keep the popup when the last token is already complete (trailing space)
	// so the user can browse subcommands and flags.
	// Never auto-apply when suppressAutoApply is set (user just dismissed
	// the completion popup with an edit key like backspace).
	if len(items) == 1 && !strings.HasSuffix(input, " ") && !l.suppressAutoApply {
		l.completions = items
		l.compIdx = 0
		l.showComp = true
		return l.applyCompletion()
	}

	// Reset after use — only suppresses auto-apply for a single triggerCompletion call.
	l.suppressAutoApply = false

	l.completions = items
	l.compIdx = 0
	l.showComp = true
	return nil
}

func (l *lineEditor) applyCompletion() tea.Cmd {
	if !l.HasCompletions() {
		return nil
	}
	sel := l.completions[l.compIdx]

	// Determine the current input token we're replacing.
	input := string(l.text)
	clean := strings.TrimPrefix(input, "/")

	// Find the last token boundary.
	if strings.HasSuffix(clean, " ") || clean == "" {
		// Append the choice with a trailing space (triggers sub-command/flag completion next).
		if strings.HasPrefix(input, "/") {
			l.SetText("/" + clean + sel.Choice + " ")
		} else {
			l.SetText(clean + sel.Choice + " ")
		}
	} else {
		// Replace the last token.
		lastSpace := strings.LastIndex(clean, " ")
		if lastSpace >= 0 {
			prefix := clean[:lastSpace+1]
			if strings.HasPrefix(input, "/") {
				l.SetText("/" + prefix + sel.Choice + " ")
			} else {
				l.SetText(prefix + sel.Choice + " ")
			}
		} else {
			if strings.HasPrefix(input, "/") {
				l.SetText("/" + sel.Choice + " ")
			} else {
				l.SetText(sel.Choice + " ")
			}
		}
	}

	// Re-trigger for cascading completions.
	l.closeCompletions()
	return l.triggerCompletion()
}

func (l *lineEditor) cycleCompletion() {
	if len(l.completions) == 0 {
		return
	}
	l.compIdx = (l.compIdx + 1) % len(l.completions)
}

func (l *lineEditor) reverseCycleCompletion() {
	if len(l.completions) == 0 {
		return
	}
	l.compIdx--
	if l.compIdx < 0 {
		l.compIdx = len(l.completions) - 1
	}
}

func (l *lineEditor) moveCompletionUp() {
	if l.compIdx > 0 {
		l.compIdx--
	}
}

func (l *lineEditor) moveCompletionDown() {
	if l.compIdx < len(l.completions)-1 {
		l.compIdx++
	}
}

func (l *lineEditor) closeCompletions() {
	l.showComp = false
	l.completions = nil
	l.compIdx = 0
}

// --- Rendering ---

// View returns the input line: "❯ /create web" with cursor highlight.
func (l *lineEditor) View() string {
	return PromptStyle.Render("❯ ") + l.renderLine()
}

// renderLine draws the text with a block cursor character.  All operations
// are rune-based so CJK characters display correctly.
func (l *lineEditor) renderLine() string {
	runes := make([]rune, 0, len(l.text))
	runes = append(runes, l.text...)

	if l.cursor >= len(runes) {
		return string(runes) + CursorStyle.Render(" ")
	}

	before := string(runes[:l.cursor])
	cursor := CursorStyle.Render(string(runes[l.cursor]))
	after := ""
	if l.cursor+1 < len(runes) {
		after = string(runes[l.cursor+1:])
	}
	return before + cursor + after
}

// renderCompletions renders the completion list in flat-list style:
//
//	init                         Initialize a new CLAUDE.md file
//	create                       Create a new project
//	semver                       Semantic versioning
func (l *lineEditor) renderCompletions() string {
	if !l.HasCompletions() {
		return ""
	}

	// Compute column widths.
	maxChoiceW := 0
	maxDescW := 0
	for _, c := range l.completions {
		choiceW := runeWidth(c.Choice)
		if choiceW > maxChoiceW {
			maxChoiceW = choiceW
		}
		descW := runeWidth(c.Description)
		if descW > maxDescW {
			maxDescW = descW
		}
	}

	// Cap the choice column.
	if maxChoiceW > 28 {
		maxChoiceW = 28
	}

	// Total available width for description.
	avail := l.width - maxChoiceW - 6 // 6 = "  " indent + "  " gap + safety
	if avail < 10 {
		avail = 10
	}
	if maxDescW > avail {
		maxDescW = avail
	}

	var sb strings.Builder
	for i, c := range l.completions {
		choice := truncateRunes(c.Choice, maxChoiceW+3) // +3 for slack
		desc := truncateRunes(c.Description, maxDescW)

		// Pad choice to fixed width.
		chPad := maxChoiceW - runeWidth(choice)
		if chPad < 0 {
			chPad = 0
		}

		if i == l.compIdx {
			sb.WriteString(CompSelectedStyle.Render(" " + choice + repeat(" ", chPad+2)))
			if desc != "" {
				sb.WriteString(CompDescStyle.Render(desc))
			}
		} else {
			sb.WriteString(CompNormalStyle.Render(" " + choice + repeat(" ", chPad+2)))
			if desc != "" {
				sb.WriteString(CompDescStyle.Render(desc))
			}
		}
		sb.WriteByte('\n')
	}

	// Trim trailing newline.
	result := sb.String()
	if len(result) > 0 && result[len(result)-1] == '\n' {
		result = result[:len(result)-1]
	}
	return result
}

// StatusLine returns the bottom status bar.
func (l *lineEditor) StatusLine() string {
	left := MutedStyle.Render("Ctrl+C quit")
	if l.HasCompletions() {
		left = MutedStyle.Render("Tab/↑↓ to navigate  ·  Enter to select  ·  Esc to cancel")
	}
	// Right-align the hint.
	w := l.width
	leftW := runeWidth(left)
	pad := w - leftW - 2
	if pad < 0 {
		pad = 0
	}
	return " " + left + repeat(" ", pad)
}

// --- Helpers ---

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func runeWidth(s string) int {
	// Simplified width - returns count of runes.
	// For CJK this is close enough for alignment since we use fixed-width columns.
	n := 0
	for range s {
		n++
	}
	return n
}
