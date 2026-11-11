// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/chat/commands"
)

// TestEveryLocalCommandHasAHandler pins the invariant that a node in
// localCommandNodes is only listed if runLocalCommand handles it.
//
// A listed node is marked Local, and a Local command is dispatched to
// runLocalCommand and *nowhere else* — the remote-command path is skipped
// entirely. A name with no case there is therefore not an unsupported command
// that fails visibly: it is one that silently does nothing.
//
// `/agent` was exactly that. Its TUI implementation was removed when the
// declaration moved to session.refs, and the node was left behind, so typing
// `/agent ops-agent` in the TUI was accepted and discarded.
//
// A handler announces itself in one of three ways — it writes to the transcript,
// it returns a command, or it quits. Only the unhandled case does none of them.
func TestEveryLocalCommandHasAHandler(t *testing.T) {
	for _, node := range localCommandNodes() {
		t.Run(node.Name, func(t *testing.T) {
			m := &Model{
				input:    newInputBox(nil),
				msgView:  newMessageView(),
				convList: newConversationList(),
			}

			cmd := m.runLocalCommand(node.Name, nil)

			if cmd == nil && len(m.msgView.messages) == 0 {
				t.Errorf("/%s is listed as a local command but nothing handles it: "+
					"the input is neither executed nor sent to the server", node.Name)
			}
		})
	}
}

// TestLocalCommandsAreNotSentToTheServer pins the other half of the contract,
// from the registry's side: the names the TUI dispatches itself are registered
// as Local, so submitInput routes them to runLocalCommand rather than to the
// chat as a message.
func TestLocalCommandsAreNotSentToTheServer(t *testing.T) {
	reg := commands.New()
	reg.AddLocal(localCommandNodes()...)

	for _, node := range localCommandNodes() {
		if !reg.IsLocal(node.Name) {
			t.Errorf("/%s is dispatched by the TUI but is not registered as local", node.Name)
		}
	}
	if reg.IsLocal("agent") {
		t.Error("/agent is still swallowed by the TUI: the server owns it now")
	}
}
