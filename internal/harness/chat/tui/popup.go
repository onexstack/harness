// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
)

// refreshPopup recomputes the input-anchored completion popup (command "/" or
// "@" mention) from the current input text. Called after every input edit.
func (m *Model) refreshPopup() {
	if m.focus != focusInput || m.popupDismissed {
		m.popup = popupNone
		return
	}
	text := m.input.Text()

	// Command palette: input begins with "/". Only open the popup when there are
	// candidates — otherwise leave it closed so Enter submits the command (an
	// empty popup would swallow the Enter via applyPopup's no-op).
	if strings.HasPrefix(text, "/") && m.reg != nil {
		cands, tokenAt := m.reg.Candidates(text)
		if len(cands) > 0 {
			items := make([]popupItem, 0, len(cands))
			for _, c := range cands {
				items = append(items, popupItem{
					display: c.Display, insert: c.Insert, desc: c.Desc, group: c.Group, danger: c.Danger,
				})
			}
			m.popup = popupCommand
			m.popupItems = items
			m.popupTokenAt = tokenAt
			m.clampPopupSel()
			return
		}
		m.popup = popupNone
		m.popupItems = nil
		return
	}

	// Mention popup: the token before the cursor begins with "@".
	if start, partial, ok := m.mentionToken(); ok {
		if items := m.mentionCandidates(partial); len(items) > 0 {
			m.popup = popupMention
			m.popupItems = items
			m.popupTokenAt = start
			m.clampPopupSel()
			return
		}
	}

	// Emoji popup: the token before the cursor begins with ":name" (unclosed).
	// Selecting inserts the emoji glyph inline into the message.
	if start, partial, ok := m.emojiToken(); ok {
		items := emojiPopupItems(partial)
		if len(items) > 0 {
			m.popup = popupEmoji
			m.popupItems = items
			m.popupTokenAt = start
			m.clampPopupSel()
			return
		}
	}

	m.popup = popupNone
	m.popupItems = nil
}

// emojiToken finds a ":name" token immediately before the cursor for the inline
// emoji picker. It returns the rune index of the ":", the partial name typed so
// far, and whether one was found. The ":" must start the token (be at line start
// or follow whitespace), the partial must be non-empty and contain only
// shortcode characters, and it must not already be a closed ":code:".
func (m *Model) emojiToken() (start int, partial string, ok bool) {
	runes := m.input.Runes()
	cur := m.input.Cursor()
	for i := cur - 1; i >= 0; i-- {
		r := runes[i]
		if r == ':' {
			if i != 0 && runes[i-1] != ' ' && runes[i-1] != '\n' {
				return 0, "", false
			}
			// An empty partial (a lone ":") is allowed — the popup then lists all
			// emojis alphabetically, filtering as more characters are typed.
			return i, string(runes[i+1 : cur]), true
		}
		if !isShortcodeRune(r) {
			return 0, "", false
		}
	}
	return 0, "", false
}

// isShortcodeRune reports whether r is valid inside an emoji shortcode name.
func isShortcodeRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') || r == '_' || r == '+' || r == '-'
}

func (m *Model) clampPopupSel() {
	if len(m.popupItems) == 0 {
		m.popupSel = 0
		return
	}
	if m.popupSel < 0 {
		m.popupSel = 0
	}
	if m.popupSel >= len(m.popupItems) {
		m.popupSel = len(m.popupItems) - 1
	}
}

// mentionToken finds an "@name" token immediately before the cursor. It returns
// the rune index of the "@", the partial name typed so far, and whether one was
// found. The "@" must start the token (be at line start or follow whitespace).
func (m *Model) mentionToken() (start int, partial string, ok bool) {
	runes := m.input.Runes()
	cur := m.input.Cursor()
	for i := cur - 1; i >= 0; i-- {
		r := runes[i]
		if r == '@' {
			if i == 0 || runes[i-1] == ' ' || runes[i-1] == '\n' {
				return i, string(runes[i+1 : cur]), true
			}
			return 0, "", false
		}
		if r == ' ' || r == '\n' {
			return 0, "", false
		}
	}
	return 0, "", false
}

// mentionCandidates returns @-mention suggestions matching partial, drawn from
// the backend member list plus participants seen in the conversation.
func (m *Model) mentionCandidates(partial string) []popupItem {
	seen := make(map[string]struct{})
	var names []string
	add := func(n string) {
		n = strings.TrimSpace(n)
		if n == "" || isRawMemberID(n) {
			return
		}
		if _, dup := seen[n]; dup {
			return
		}
		seen[n] = struct{}{}
		names = append(names, n)
	}
	for _, n := range m.members {
		add(n)
	}
	for n := range m.participants {
		add(n)
	}

	q := strings.ToLower(partial)
	items := make([]popupItem, 0, len(names))
	for _, n := range names {
		if q == "" || strings.Contains(strings.ToLower(n), q) {
			items = append(items, popupItem{display: n, insert: n})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].display < items[j].display })
	return items
}

// isRawMemberID reports whether s looks like a Lark raw identifier (open_id
// "ou_", app_id "cli_", chat_id "oc_", union_id "on_", etc.) rather than a
// human display name. Such tokens can leak into the mention list when the
// backend is unable to resolve a sender's name; drop them so @-autocomplete
// only offers real names.
func isRawMemberID(s string) bool {
	for _, p := range []string{"ou_", "on_", "oc_", "om_", "od_", "cli_"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// applyPopup inserts the selected candidate into the input. When closeAfter is
// true (Enter) the popup is dismissed and nothing is sent; otherwise (Tab) it
// stays open to allow chained completion.
func (m *Model) applyPopup(closeAfter bool) {
	if m.popup == popupNone || len(m.popupItems) == 0 {
		return
	}
	m.clampPopupSel()
	it := m.popupItems[m.popupSel]
	switch m.popup {
	case popupCommand:
		m.input.ReplaceToCursor(m.popupTokenAt, it.insert+" ")
	case popupMention:
		m.input.ReplaceToCursor(m.popupTokenAt, "@"+it.insert+" ")
	case popupEmoji:
		// Insert the glyph inline (no trailing space so the user can keep typing).
		m.input.ReplaceToCursor(m.popupTokenAt, it.insert)
	}
	if closeAfter {
		m.popupDismissed = true
		m.popup = popupNone
		m.popupItems = nil
	} else {
		m.popupDismissed = false
		m.refreshPopup()
	}
}

// popupMaxRows is the most candidate rows the popup shows before it windows.
const popupMaxRows = 8

// popupVisibleItems returns how many candidate rows the popup shows. It is
// capped both to popupMaxRows and to the vertical space available above the
// input line + help, so the popup can never push the input box off-screen.
func (m *Model) popupVisibleItems() int {
	n := len(m.popupItems)
	if n == 0 {
		return 0
	}
	if n > popupMaxRows {
		n = popupMaxRows
	}
	// Budget: content(≥1) + statusbar(1) + [title(1) + items + border(2)] +
	// input(displayLines) + divider(1) must fit in m.height. Solve for items.
	avail := m.height - m.input.displayLines() - 6
	if n > avail {
		n = avail
	}
	if n < 1 {
		n = 1 // always show at least one row when a popup is open
	}
	return n
}

// popupHeight returns the number of terminal rows the popup occupies (0 when
// hidden): a title row, the visible candidate rows, and the top+bottom border.
func (m *Model) popupHeight() int {
	if m.popup == popupNone || len(m.popupItems) == 0 {
		return 0
	}
	return m.popupVisibleItems() + 3 // title(1) + border(2)
}

// renderPopup renders the completion popup as a bordered box.
func (m *Model) renderPopup() string {
	if m.popup == popupNone || len(m.popupItems) == 0 {
		return ""
	}
	// Indent the box so its left edge aligns with the input "> " prompt when the
	// sidebar is visible (the input box itself is indented by inputIndent()).
	indent := m.inputIndent()
	boxW := m.width - indent - 2
	if boxW < 20 {
		boxW = 20
	}

	// Window of visible items around the selection. The count matches
	// popupHeight()'s reservation so the box never overflows the input line.
	maxRows := m.popupVisibleItems()
	start := 0
	if m.popupSel >= maxRows {
		start = m.popupSel - maxRows + 1
	}
	end := start + maxRows
	if end > len(m.popupItems) {
		end = len(m.popupItems)
	}

	var rows []string
	title := "commands"
	switch m.popup {
	case popupMention:
		title = "mention"
	case popupEmoji:
		title = "emoji"
	}
	rows = append(rows, mutedStyle.Render(title))
	for i := start; i < end; i++ {
		it := m.popupItems[i]
		label := it.display
		if it.group != "" {
			label = fmt.Sprintf("%-14s %s", it.display, mutedStyle.Render("["+shortGroup(it.group)+"]"))
		}
		if it.danger {
			label += " " + errorStyle.Render("⚠")
		}
		if it.desc != "" {
			label = fmt.Sprintf("%-24s %s", label, mutedStyle.Render(truncate(it.desc, boxW-26)))
		}
		if i == m.popupSel {
			rows = append(rows, selectedConvStyle.Render(truncate(label, boxW-2)))
		} else {
			rows = append(rows, truncate(label, boxW-2))
		}
	}
	box := searchBoxStyle.Width(boxW).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
	if indent > 0 {
		return indentLines(box, indent)
	}
	return box
}

// shortGroup abbreviates group labels in the narrow candidate popup to save
// width (e.g. "Global" → "G").
func shortGroup(g string) string {
	if g == "Global" {
		return "G"
	}
	return g
}

// truncate shortens s (rune-aware) to at most w columns.
func truncate(s string, w int) string {
	if w < 1 {
		w = 1
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return string(r[:w])
}
