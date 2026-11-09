// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// typeTab describes one selectable conversation category in the sidebar's
// horizontal tab strip (group/p2p/robot/platform/code). The label is the full
// Chinese name; the strip renders only its first rune to stay compact.
type typeTab struct {
	key   string
	icon  string
	label string
}

// typeTabs is the fixed category list shown as a horizontal strip at the top of
// the sidebar.
var typeTabs = []typeTab{
	{key: "group", icon: "#", label: "群聊"},
	{key: "p2p", icon: "@", label: "私聊"},
	{key: "robot", icon: "🤖", label: "机器人"},
	{key: "platform", icon: "⚙", label: "平台"},
	{key: "code", icon: "💻", label: "编码"},
}

// TypeSelector is a single-row horizontal tab strip. Selecting a category
// filters the ConversationList (or switches to the code-session list).
type TypeSelector struct {
	selected int
	width    int
	height   int
	focused  bool
}

func newTypeSelector() *TypeSelector {
	return &TypeSelector{}
}

func (ts *TypeSelector) setSize(w, h int)  { ts.width, ts.height = w, h }
func (ts *TypeSelector) setFocused(f bool) { ts.focused = f }

func (ts *TypeSelector) moveLeft() {
	if ts.selected > 0 {
		ts.selected--
	}
}

func (ts *TypeSelector) moveRight() {
	if ts.selected < len(typeTabs)-1 {
		ts.selected++
	}
}

// SelectedType returns the key of the currently selected category.
func (ts *TypeSelector) SelectedType() string {
	if ts.selected < 0 || ts.selected >= len(typeTabs) {
		return typeTabs[0].key
	}
	return typeTabs[ts.selected].key
}

// selectType selects the category with the given key, if present.
func (ts *TypeSelector) selectType(key string) {
	for i, t := range typeTabs {
		if t.key == key {
			ts.selected = i
			return
		}
	}
}

// tabLabel renders one tab's compact label ("icon + first rune").
func tabLabel(t typeTab) string {
	return " " + t.icon + " " + string([]rune(t.label)[:1]) + " "
}

// selectAtX selects the category under the given x (0-based, relative to the
// strip's left edge). Returns true when a tab was hit.
func (ts *TypeSelector) selectAtX(x int) bool {
	cur := 0
	for i, t := range typeTabs {
		w := runewidth.StringWidth(tabLabel(t))
		if x >= cur && x < cur+w {
			ts.selected = i
			return true
		}
		cur += w
	}
	return false
}

func (ts *TypeSelector) view() string {
	var sb strings.Builder
	for i, t := range typeTabs {
		label := tabLabel(t)
		if i == ts.selected {
			sb.WriteString(selectedConvStyle.Render(label))
		} else {
			sb.WriteString(normalConvStyle.Render(label))
		}
	}
	return sb.String()
}
