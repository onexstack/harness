// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import "charm.land/bubbles/v2/key"

// keyMap is the single source of truth for keyboard shortcuts: each binding
// carries the actual keys (keys) and the human-readable help text (help) shown
// in the F1 overlay. Keeping them together prevents the help text from drifting
// away from the real key handling in keys.go.
type keyMap struct {
	Up          key.Binding
	Down        key.Binding
	Left        key.Binding
	Right       key.Binding
	Enter       key.Binding
	Tab         key.Binding
	Esc         key.Binding
	JumpInput   key.Binding
	PgUp        key.Binding
	PgDown      key.Binding
	End         key.Binding
	PrevConv    key.Binding
	NextConv    key.Binding
	NextUnread  key.Binding
	Filter      key.Binding
	Palette     key.Binding
	Newline     key.Binding
	Editor      key.Binding
	Copy        key.Binding
	OpenLink    key.Binding
	Reply       key.Binding
	SelectPrev  key.Binding
	SelectNext  key.Binding
	ToggleSide  key.Binding
	CodePane    key.Binding
	CodeRestart key.Binding
	ErrorLog    key.Binding
	ToggleTheme key.Binding
	Help        key.Binding
	Quit        key.Binding
}

var km = keyMap{
	Up:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "move selection / scroll up")),
	Down:      key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "move selection / scroll down")),
	Left:      key.NewBinding(key.WithKeys("left"), key.WithHelp("←", "previous panel")),
	Right:     key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "next panel")),
	Enter:     key.NewBinding(key.WithKeys("enter"), key.WithHelp("Enter", "open conversation / send message")),
	Tab:       key.NewBinding(key.WithKeys("tab"), key.WithHelp("Tab", "switch focus / complete")),
	Esc:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("Esc", "go back / cancel")),
	JumpInput: key.NewBinding(key.WithKeys("i", "a"), key.WithHelp("i / a", "jump to input")),
	PgUp:      key.NewBinding(key.WithKeys("pgup"), key.WithHelp("PgUp", "scroll messages up")),
	PgDown:    key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("PgDn", "scroll messages down")),
	End:       key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("End / G", "jump to latest message")),

	PrevConv:   key.NewBinding(key.WithKeys("ctrl+p", "alt+up"), key.WithHelp("Ctrl+P", "previous conversation")),
	NextConv:   key.NewBinding(key.WithKeys("ctrl+n", "alt+down"), key.WithHelp("Ctrl+N", "next conversation")),
	NextUnread: key.NewBinding(key.WithKeys("ctrl+]"), key.WithHelp("Ctrl+]", "next unread conversation")),
	Filter:     key.NewBinding(key.WithKeys("ctrl+f"), key.WithHelp("Ctrl+F", "filter list / find in messages")),
	Palette:    key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("Ctrl+S", "unified palette (会话/#群/@人//命令/?搜消息)")),

	Newline: key.NewBinding(key.WithKeys("shift+enter", "ctrl+j"), key.WithHelp("Shift+Enter", "newline (multi-line)")),
	Editor:  key.NewBinding(key.WithKeys("ctrl+g"), key.WithHelp("Ctrl+G", "open $EDITOR for a long message")),

	Copy:     key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy selected message")),
	OpenLink: key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open link in selected message")),
	Reply:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "reply to selected message")),

	SelectPrev: key.NewBinding(key.WithKeys("["), key.WithHelp("[", "select previous message")),
	SelectNext: key.NewBinding(key.WithKeys("]"), key.WithHelp("]", "select next message")),

	ToggleSide:  key.NewBinding(key.WithKeys("ctrl+b"), key.WithHelp("Ctrl+B", "toggle sidebar")),
	CodePane:    key.NewBinding(key.WithKeys("f2"), key.WithHelp("F2", "编码 pane: focus / back to sidebar")),
	CodeRestart: key.NewBinding(key.WithKeys("f3"), key.WithHelp("F3", "编码 pane: restart session")),
	ErrorLog:    key.NewBinding(key.WithKeys("ctrl+l"), key.WithHelp("Ctrl+L", "error log")),
	ToggleTheme: key.NewBinding(key.WithKeys("ctrl+t"), key.WithHelp("Ctrl+T", "toggle light/dark theme")),
	Help:        key.NewBinding(key.WithKeys("f1"), key.WithHelp("F1", "this help")),
	Quit:        key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("Ctrl+C", "quit (F2 leaves the 编码 pane first)")),
}

// helpSections groups bindings into the F1 overlay's columns, in display order.
var helpSections = [][]key.Binding{
	{km.Up, km.Down, km.Enter, km.Tab, km.Esc, km.JumpInput, km.PgUp, km.PgDown, km.End},
	{km.Palette, km.PrevConv, km.NextConv, km.NextUnread, km.Filter},
	{km.Newline, km.Editor, km.Copy, km.OpenLink, km.Reply, km.SelectPrev, km.SelectNext},
	{km.ToggleSide, km.CodePane, km.CodeRestart, km.ErrorLog, km.ToggleTheme, km.Help, km.Quit},
}

// ShortHelp returns the most important bindings for the single-line bottom help
// bar. Implements bubbles/help.KeyMap.
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Enter, k.Newline, k.Filter, k.Palette, k.Help, k.Quit}
}

// FullHelp returns all bindings grouped into columns for the F1 overlay.
// Implements bubbles/help.KeyMap.
func (k keyMap) FullHelp() [][]key.Binding {
	return helpSections
}
