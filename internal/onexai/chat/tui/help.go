// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"strings"

	"charm.land/bubbles/v2/help"
)

// renderHelp renders the full-screen F1 help overlay using bubbles/help. The
// bindings (and their help text) come from the keyMap — the single source of
// truth in keymap.go — so the overlay can never drift from the real keys.
func (m *Model) renderHelp() string {
	h := help.New()
	h.ShowAll = true
	h.SetWidth(m.width - 4)
	h.Styles.FullKey = promptStyle
	h.Styles.FullDesc = mutedStyle
	h.Styles.FullSeparator = mutedStyle
	h.Styles.Ellipsis = mutedStyle

	var sb strings.Builder
	sb.WriteString(titleStyle.Render("Keyboard Shortcuts") + "\n")
	sb.WriteString(gradientDivider(m.width) + "\n\n")
	sb.WriteString(h.View(km) + "\n")
	sb.WriteString(helpStyle.Render("Press F1 or Esc to close"))
	return sb.String()
}
