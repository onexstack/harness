// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"strings"

	"github.com/mattn/go-runewidth"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// CodeList renders the "编码" (coding) category's middle column: a list of
// locally persisted coding sessions followed by a fixed [新建编程] (New coding
// session) action button.
//
// selected is an index into sessions, or -1 for the trailing [新建编程] (New
// coding session) button.
type CodeList struct {
	sessions []store.CodeSession
	selected int
	width    int
	height   int
	focused  bool
}

func newCodeList() *CodeList {
	return &CodeList{selected: -1}
}

func (cl *CodeList) setSize(w, h int)                  { cl.width, cl.height = w, h }
func (cl *CodeList) setFocused(f bool)                 { cl.focused = f }
func (cl *CodeList) setSessions(s []store.CodeSession) { cl.sessions = s }

// headerRows returns the number of non-item rows (title + divider).
func (cl *CodeList) headerRows() int { return 2 }

func (cl *CodeList) moveUp() {
	if cl.selected == -1 {
		if n := len(cl.sessions); n > 0 {
			cl.selected = n - 1
		}
	} else if cl.selected > 0 {
		cl.selected--
	}
}

func (cl *CodeList) moveDown() {
	if cl.selected == -1 {
		return
	}
	if cl.selected < len(cl.sessions)-1 {
		cl.selected++
	} else {
		cl.selected = -1
	}
}

// selectAtY selects the row under y (0-based). Returns true when a row was hit.
// Rows: title(0), divider(1), then one session per row, then the button.
func (cl *CodeList) selectAtY(y int) bool {
	idx := y - cl.headerRows()
	if idx < 0 || idx > len(cl.sessions) {
		return false
	}
	if idx == len(cl.sessions) {
		cl.selected = -1
	} else {
		cl.selected = idx
	}
	return true
}

// isButtonSelected reports whether the [新建编程] (New coding session) button is
// the selection.
func (cl *CodeList) isButtonSelected() bool { return cl.selected == -1 }

// maxItemWidth returns the widest row (session name or the button), backing the
// auto-fit sizing of the column.
func (cl *CodeList) maxItemWidth() int {
	w := runewidth.StringWidth("[新建编程]")
	for _, s := range cl.sessions {
		if cw := runewidth.StringWidth("💻 " + s.Name); cw > w {
			w = cw
		}
	}
	return w
}

func (cl *CodeList) view() string {
	var sb strings.Builder

	title := titleStyle.Render("编码")
	if cl.focused {
		title = focusedTitleStyle.Render("编码")
	}
	sb.WriteString(title + "\n")
	sb.WriteString(mutedStyle.Render(strings.Repeat("─", cl.width)) + "\n")

	rows := cl.headerRows()
	for i, s := range cl.sessions {
		line := " " + "💻" + " " + s.Name + " "
		if i == cl.selected {
			sb.WriteString(selectedConvStyle.Width(cl.width).Render(line) + "\n")
		} else {
			sb.WriteString(normalConvStyle.Render(line) + "\n")
		}
		rows++
	}

	// The [新建编程] (New coding session) action button is always the last row.
	button := " " + "[新建编程]" + " "
	if cl.selected == -1 {
		sb.WriteString(selectedConvStyle.Width(cl.width).Render(button) + "\n")
	} else {
		sb.WriteString(titleStyle.Render(button) + "\n")
	}
	rows++

	for i := rows; i < cl.height; i++ {
		sb.WriteString("\n")
	}
	return sb.String()
}
