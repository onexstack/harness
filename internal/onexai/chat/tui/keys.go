// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import tea "charm.land/bubbletea/v2"

// isQuit reports the quit chord. The TUI is modeless (the input box is always
// typeable), so quitting is Ctrl+C only — a bare "q" is an ordinary character.
func isQuit(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 'c'
}

// isPrevConv / isNextConv are the direct conversation-switch accelerators that
// work from anywhere (so users never have to leave the input): Ctrl+P/Ctrl+N or
// Alt+Up/Alt+Down.
func isPrevConv(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return (k.Mod.Contains(tea.ModCtrl) && k.Code == 'p') ||
		(k.Mod.Contains(tea.ModAlt) && k.Code == tea.KeyUp)
}

func isNextConv(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return (k.Mod.Contains(tea.ModCtrl) && k.Code == 'n') ||
		(k.Mod.Contains(tea.ModAlt) && k.Code == tea.KeyDown)
}

// isNextUnread jumps to the next conversation with unread messages (Ctrl+]).
func isNextUnread(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == ']'
}

func isEsc(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyEscape
}

func isEnter(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyEnter
}

func isTab(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyTab
}

func isUp(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Code == tea.KeyUp || k.Code == 'k'
}

func isDown(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Code == tea.KeyDown || k.Code == 'j'
}

func isLeft(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyLeft
}

func isRight(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyRight
}

func isInsert(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == 'i' || msg.Key().Code == 'a'
}

func isHelp(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyF1
}

// isF2 moves focus into (or out of) the embedded 编码 (coding) pane. It is the only
// binding the chat keeps for itself while Claude Code has the keyboard.
func isF2(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyF2
}

// isF3 restarts the 编码 (coding) pane with a fresh session, for when the one it was
// resuming no longer exists.
func isF3(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyF3
}

func isEnd(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Code == tea.KeyEnd || k.Code == 'G'
}

func isCopyKey(msg tea.KeyPressMsg) bool     { return msg.Key().Code == 'y' }
func isOpenLinkKey(msg tea.KeyPressMsg) bool { return msg.Key().Code == 'o' }
func isReplyKey(msg tea.KeyPressMsg) bool    { return msg.Key().Code == 'r' }

// isSelectPrev / isSelectNext move the message-level selection cursor.
func isSelectPrev(msg tea.KeyPressMsg) bool { return msg.Key().Code == '[' }
func isSelectNext(msg tea.KeyPressMsg) bool { return msg.Key().Code == ']' }

func isPgUp(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyPgUp
}

func isPgDown(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyPgDown
}

func isCtrlL(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 'l'
}

func isCtrlB(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 'b'
}

func isCtrlT(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 't'
}

func isCtrlF(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 'f'
}

func isCtrlG(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 'g'
}

// isCtrlS opens the unified palette. (Ctrl+K is intentionally NOT used — it is
// the readline "cut to end of line" binding inside the input box.)
func isCtrlS(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 's'
}

func isBackspace(msg tea.KeyPressMsg) bool {
	return msg.Key().Code == tea.KeyBackspace
}

// isNewlineKey reports whether the key should insert a literal newline in the
// input rather than submit. Shift+Enter is the primary binding (Bubble Tea v2
// enables modifyOtherKeys + the Kitty keyboard protocol, so it is distinguishable
// from a plain Enter on modern terminals); Ctrl+J is the fallback that works on
// every terminal.
func isNewlineKey(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	if k.Code == tea.KeyEnter && k.Mod.Contains(tea.ModShift) {
		return true
	}
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 'j'
}
