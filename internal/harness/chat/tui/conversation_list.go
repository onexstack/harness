// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"fmt"
	"io"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/mattn/go-runewidth"

	"code.feizaonet.com/ai/harness/internal/harness/chat"
)

// convItem adapts a chat.Conversation to the bubbles/list.Item interface. Only
// FilterValue (the name) participates in filtering; the type icon and unread
// styling are drawn by convDelegate from the conversation's own fields plus a
// shared unread map.
type convItem struct{ conv chat.Conversation }

func (c convItem) FilterValue() string { return c.conv.Name }

// convSpacing is the number of blank rows inserted between conversation rows.
// Bump it to give the list more breathing room (see convDelegate.Spacing).
const convSpacing = 0

// convRowHeight is the screen rows one conversation occupies: its content row
// plus the trailing spacer. Mouse row→index mapping divides by this value.
const convRowHeight = 1 + convSpacing

// sidebarHeaderRows is the number of fixed rows above the conversation list in
// the sidebar: the horizontal tab strip plus the divider beneath it. Mouse y
// offsets subtract it to reach the list's own row space.
const sidebarHeaderRows = 2

// convDelegate renders a single-line conversation row: type icon, (truncated)
// name, and — when unread — an orange title (no dot). It reads unread counts
// through a pointer to the ConversationList's own map, so unread updates need
// no item rebuild.
type convDelegate struct {
	unread *map[string]int
}

func (d convDelegate) Height() int  { return 1 }
func (d convDelegate) Spacing() int { return convSpacing }
func (d convDelegate) Update(tea.Msg, *list.Model) tea.Cmd {
	return nil
}

func (d convDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	ci, ok := item.(convItem)
	if !ok {
		return
	}
	c := ci.conv

	unread := (*d.unread)[c.ID] > 0

	nameWidth := m.Width() - 4 // icon + space + padding
	if nameWidth < 1 {
		nameWidth = 1
	}
	name := c.Name
	nr := []rune(name)
	if len(nr) > nameWidth {
		name = string(nr[:nameWidth])
	}
	line := fmt.Sprintf("%s %-*s", convIcon(c.Type), nameWidth, name)

	var style lipgloss.Style
	switch {
	case index == m.Index():
		style = selectedConvStyle
	case unread:
		style = unreadConvStyle
	default:
		style = normalConvStyle
	}
	_, _ = fmt.Fprint(w, style.Render(line))
}

// ConversationList is the left-panel component. It wraps bubbles/list for the
// actual navigation/windowing, while keeping the type-filter and unread state
// (and the fixed title + filter chrome) on this struct.
type ConversationList struct {
	list       list.Model
	delegate   convDelegate
	unread     map[string]int // conv ID → unread count
	typeFilter string         // active type tab ("" = all, else group/p2p/robot/platform)
	filter     string         // Ctrl+F live filter query ("" = inactive)
	width      int
	height     int
	focused    bool // true when this panel has keyboard focus

	convs []chat.Conversation // master list, ordered group→p2p→robot→platform→others
}

func newConversationList() *ConversationList {
	cl := &ConversationList{unread: make(map[string]int)}
	cl.delegate = convDelegate{unread: &cl.unread}
	cl.list = list.New(nil, cl.delegate, 0, 0)
	cl.list.SetShowTitle(false)
	cl.list.SetShowFilter(false)
	cl.list.SetShowStatusBar(false)
	cl.list.SetShowPagination(false)
	cl.list.SetShowHelp(false)
	cl.list.SetFilteringEnabled(false)
	cl.list.DisableQuitKeybindings()
	cl.list.InfiniteScrolling = true
	return cl
}

func (cl *ConversationList) setFocused(f bool) { cl.focused = f }

func (cl *ConversationList) incrementUnread(convID string) { cl.unread[convID]++ }

func (cl *ConversationList) clearUnread(convID string) { delete(cl.unread, convID) }

func (cl *ConversationList) setSize(width, height int) {
	cl.width = width
	cl.height = height
	cl.applyListSize()
}

// applyListSize sizes the wrapped list to the panel minus the fixed title +
// divider (+ filter) chrome rows.
func (cl *ConversationList) applyListSize() {
	h := cl.height - cl.headerRows()
	if h < 1 {
		h = 1
	}
	cl.list.SetSize(cl.width, h)
}

// setFilter sets the live filter query. An empty query disables filtering.
func (cl *ConversationList) setFilter(q string) {
	cl.filter = q
	cl.rebuild()
}

// setTypeFilter restricts the list to a single conversation type ("" = all).
func (cl *ConversationList) setTypeFilter(t string) {
	cl.typeFilter = t
	cl.rebuild()
}

// setItems replaces the item list, preserving the current selection by ID.
func (cl *ConversationList) setItems(items []chat.Conversation) {
	prevID := ""
	if prev := cl.SelectedConv(); prev != nil {
		prevID = prev.ID
	}
	cl.convs = orderByType(items)
	cl.rebuild()
	if prevID != "" {
		cl.selectByID(prevID)
	}
}

// rebuild pushes the current (type- + name-filtered) conversation set into the
// wrapped list.
func (cl *ConversationList) rebuild() {
	_ = cl.list.SetItems(toConvItems(cl.navItems()))
}

// allItems returns every conversation ordered group → p2p → robot → platform →
// others, ignoring the filter. Used by the global search and bulk subscribe.
func (cl *ConversationList) allItems() []chat.Conversation {
	return cl.convs
}

// navItems returns the flat, navigable list (allItems filtered by the active
// type tab, then by the Ctrl+F query).
func (cl *ConversationList) navItems() []chat.Conversation {
	out := make([]chat.Conversation, 0, len(cl.convs))
	for _, c := range cl.convs {
		if cl.typeFilter != "" && c.Type != cl.typeFilter {
			continue
		}
		out = append(out, c)
	}
	q := strings.ToLower(strings.TrimSpace(cl.filter))
	if q == "" {
		return out
	}
	filtered := make([]chat.Conversation, 0, len(out))
	for _, c := range out {
		if fuzzyMatch(c.Name, q) {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

// orderByType orders conversations group → p2p → robot → platform → others.
func orderByType(items []chat.Conversation) []chat.Conversation {
	var groups, p2ps, robots, platforms, others []chat.Conversation
	for _, c := range items {
		switch c.Type {
		case "group":
			groups = append(groups, c)
		case "p2p":
			p2ps = append(p2ps, c)
		case "robot":
			robots = append(robots, c)
		case "platform":
			platforms = append(platforms, c)
		default:
			others = append(others, c)
		}
	}
	result := make([]chat.Conversation, 0, len(items))
	result = append(result, groups...)
	result = append(result, p2ps...)
	result = append(result, robots...)
	result = append(result, platforms...)
	result = append(result, others...)
	return result
}

func toConvItems(convs []chat.Conversation) []list.Item {
	items := make([]list.Item, len(convs))
	for i, c := range convs {
		items[i] = convItem{conv: c}
	}
	return items
}

func (cl *ConversationList) moveUp()   { cl.list.CursorUp() }
func (cl *ConversationList) moveDown() { cl.list.CursorDown() }

// selectNextUnread advances the selection to the next conversation (wrapping)
// that has unread messages, within the current filtered view. Returns false if
// none has unread.
func (cl *ConversationList) selectNextUnread() bool {
	items := cl.list.Items()
	n := len(items)
	if n == 0 {
		return false
	}
	cur := cl.list.Index()
	for i := 1; i <= n; i++ {
		idx := (cur + i) % n
		if ci, ok := items[idx].(convItem); ok && cl.unread[ci.conv.ID] > 0 {
			cl.list.Select(idx)
			return true
		}
	}
	return false
}

// SelectedConv returns the currently selected conversation, or nil.
func (cl *ConversationList) SelectedConv() *chat.Conversation {
	if it := cl.list.SelectedItem(); it != nil {
		if ci, ok := it.(convItem); ok {
			c := ci.conv
			return &c
		}
	}
	return nil
}

// selectByID selects the item with the given ID (in the filtered nav order).
func (cl *ConversationList) selectByID(id string) {
	for i, it := range cl.list.Items() {
		if ci, ok := it.(convItem); ok && ci.conv.ID == id {
			cl.list.Select(i)
			return
		}
	}
}

func convIcon(t string) string {
	switch t {
	case "group":
		return "#"
	case "p2p":
		return "@"
	case "robot":
		return "🤖"
	case "platform":
		return "⚙"
	default:
		return "·"
	}
}

// maxItemWidth returns the display width of the widest visible conversation
// (icon + space + name). It backs the auto-fit sizing of the conversations
// column. Returns 0 when the list is empty.
func (cl *ConversationList) maxItemWidth() int {
	w := 0
	for _, c := range cl.navItems() {
		if cw := runewidth.StringWidth(convIcon(c.Type) + " " + c.Name); cw > w {
			w = cw
		}
	}
	return w
}

// headerRows returns the number of non-item rows at the top of the panel (a
// filter line when filtering; the "Conversations" title/divider were removed).
func (cl *ConversationList) headerRows() int {
	if cl.filter != "" {
		return 1
	}
	return 0
}

// selectAtY maps a y coordinate (0-based, relative to the panel top) to a
// conversation index and selects it. Returns true if an item row was hit.
func (cl *ConversationList) selectAtY(y int) bool {
	hr := cl.headerRows()
	if y < hr {
		return false
	}
	rel := y - hr
	start, end := cl.list.Paginator.GetSliceBounds(len(cl.list.Items()))
	idx := start + rel/convRowHeight
	if rel < 0 || idx >= end || idx >= len(cl.list.Items()) {
		return false
	}
	cl.list.Select(idx)
	return true
}

// indexAtY maps a y coordinate (0-based, relative to the panel top) to a
// conversation index WITHOUT changing the selection, for drag-selection copy.
// Returns -1 when the row is not an item.
func (cl *ConversationList) indexAtY(y int) int {
	hr := cl.headerRows()
	if y < hr {
		return -1
	}
	rel := y - hr
	start, end := cl.list.Paginator.GetSliceBounds(len(cl.list.Items()))
	idx := start + rel/convRowHeight
	if rel < 0 || idx >= end || idx >= len(cl.list.Items()) {
		return -1
	}
	return idx
}

// selectionText returns the conversation rows in the sidebar rows [y1, y2]
// (0-based screen rows relative to the sidebar top: 0=tab strip, 1=divider,
// 2+=list), joined by newlines. Used by mouse drag-selection copy so only the
// sidebar's rows are captured, never the neighbouring chat pane.
func (cl *ConversationList) selectionText(y1, y2 int) string {
	var sb strings.Builder
	last := -1
	for y := y1; y <= y2; y++ {
		if y < sidebarHeaderRows { // the tab strip + divider are not conversation rows
			continue
		}
		idx := cl.indexAtY(y - sidebarHeaderRows)
		if idx < 0 || idx >= len(cl.list.Items()) || idx == last {
			continue
		}
		last = idx
		ci, ok := cl.list.Items()[idx].(convItem)
		if !ok {
			continue
		}
		sb.WriteString(convIcon(ci.conv.Type) + " " + ci.conv.Name)
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

func (cl *ConversationList) view() string {
	var sb strings.Builder

	if cl.filter != "" {
		q := "🔍 " + cl.filter
		runes := []rune(q)
		if len(runes) > cl.width {
			q = string(runes[:cl.width])
		}
		sb.WriteString(searchPromptStyle.Render(q) + "\n")
	}

	cl.applyListSize()

	if len(cl.navItems()) == 0 {
		sb.WriteString(mutedStyle.Render("  暂无会话") + "\n")
		for i := 1 + cl.headerRows(); i < cl.height; i++ {
			sb.WriteString("\n")
		}
		return sb.String()
	}

	sb.WriteString(cl.list.View())
	return sb.String()
}
