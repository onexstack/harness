// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"code.feizaonet.com/ai/harness/internal/harness/chat"
	"code.feizaonet.com/ai/harness/internal/harness/chat/commands"
	"github.com/onexstack/onexai/pkg/media"
)

// localOutputMessage carries deferred output from a client-side command (e.g. the
// result of an async member fetch) back into the message pane.
type localOutputMessage struct{ text string }

// localCommandNodes returns the client-side "global" commands. They are added to
// the registry (marked Local) so they appear in completion and /help under the
// [Global] group, and are dispatched in the TUI rather than sent to the server.
//
// Every name listed here must have a case in runLocalCommand. A node whose name
// has none is worse than an unsupported command: being marked Local means the
// text is never sent to the server either, so the command is swallowed in
// silence. `/agent` was one — its TUI implementation was removed when the
// declaration moved to session.refs, and the node was left behind.
func localCommandNodes() []*commands.Node {
	return []*commands.Node{
		{Name: "cd", Short: "Switch to a conversation, or list all (/cd #room|@user)", Group: "Global"},
		{Name: "img", Short: "Send an image (/img <path> [text])", Group: "Global"},
		{Name: "users", Short: "List members of the current conversation", Group: "Global"},
		{Name: "emojis", Short: "List emojis (type :name in a message to insert one)", Group: "Global"},
		{Name: "help", Short: "Show available commands", Group: "Global"},
		{Name: "exit", Short: "Exit harness chat", Group: "Global"},
	}
}

// runLocalCommand dispatches a client-side "global" command. All output is
// rendered into the message pane; nothing is sent to the server.
func (m *Model) runLocalCommand(name string, args []string) tea.Cmd {
	switch name {
	case "exit", "quit":
		return tea.Quit
	case "help":
		m.showLocalOutput(m.formatHelp())
	case "users":
		return m.cmdUsers()
	case "emojis":
		filter := ""
		if len(args) > 0 {
			filter = args[0]
		}
		m.showLocalOutput(formatEmojiList(filter))
	case "cd":
		return m.cmdCd(args)
	case "img":
		return m.cmdImg(args)
	}
	return nil
}

// --- /img --------------------------------------------------------------------

// imageReadyMessage carries the result of an /img upload back to the update loop,
// where the message can be sent and shown. The upload is I/O and runs in a
// command's goroutine; only the loop may touch the view.
type imageReadyMessage struct {
	text string
	refs []media.Ref
	err  error
}

// cmdImg sends a local image file as a message: upload its bytes, then send the
// reference that came back.
//
// The two steps are the attachment shape the whole client uses — see the note on
// UploadAsset — and the TUI is only the last place to wire it up: the upload and
// the image renderer already existed, and nothing in the send path could carry
// what they produce.
func (m *Model) cmdImg(args []string) tea.Cmd {
	if len(args) == 0 {
		m.showLocalOutput("用法：/img <图片路径> [随图发送的文字]")
		return nil
	}
	path := args[0]
	text := strings.Join(args[1:], " ")
	client := m.client
	return func() tea.Msg {
		data, err := os.ReadFile(path)
		if err != nil {
			return imageReadyMessage{err: fmt.Errorf("读取 %s：%w", path, err)}
		}
		// No media type is declared: the service sniffs it from the bytes, and a
		// client's guess would only be a claim the server has to check anyway.
		asset, err := client.UploadAsset(filepath.Base(path), "", data)
		if err != nil {
			return imageReadyMessage{err: fmt.Errorf("上传 %s：%w", path, err)}
		}
		return imageReadyMessage{text: text, refs: []media.Ref{{
			AssetID:  asset.AssetID,
			URL:      asset.URL,
			MimeType: asset.MimeType,
			Size:     asset.Size,
			Width:    int(asset.Width),
			Height:   int(asset.Height),
			Name:     asset.Name,
		}}}
	}
}

// showLocalOutput appends a bot-styled message from "harness" with the given
// (markdown) text and keeps the view pinned to the bottom.
func (m *Model) showLocalOutput(text string) {
	m.msgView.appendMessage(ChatMessage{
		SenderName: "harness",
		Content:    text,
		Time:       time.Now(),
		IsBot:      true,
	})
	m.msgView.jumpToBottom()
}

// --- /cd ---------------------------------------------------------------------

// cmdCd switches to a conversation by name, or lists all conversations when no
// target is given.
func (m *Model) cmdCd(args []string) tea.Cmd {
	if len(args) == 0 {
		m.showLocalOutput(m.formatConvList())
		return nil
	}
	q := strings.Join(args, " ")
	conv := m.findConvByName(q)
	if conv == nil {
		m.showLocalOutput("No conversation matching: " + q)
		return nil
	}
	m.convList.selectByID(conv.ID)
	return m.switchToSelectedConv()
}

// findConvByName resolves a conversation by (case-insensitive) name, ignoring a
// leading "#"/"@". It prefers an exact match, then a unique prefix match.
func (m *Model) findConvByName(q string) *chat.Conversation {
	q = strings.ToLower(strings.TrimSpace(q))
	q = strings.TrimPrefix(q, "#")
	q = strings.TrimPrefix(q, "@")
	if q == "" {
		return nil
	}
	items := m.convList.allItems()
	for i := range items {
		if strings.ToLower(items[i].Name) == q {
			return &items[i]
		}
	}
	for i := range items {
		if strings.HasPrefix(strings.ToLower(items[i].Name), q) {
			return &items[i]
		}
	}
	return nil
}

// cdArgCandidates is the dynamic-argument completer for "/cd <target>": it
// offers conversation names (with a #/@ type icon shown, name inserted).
func (m *Model) cdArgCandidates(partial string) []commands.Candidate {
	partial = strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(partial, "#"), "@"))
	var cands []commands.Candidate
	for _, c := range m.convList.allItems() {
		if partial != "" && !strings.HasPrefix(strings.ToLower(c.Name), partial) {
			continue
		}
		cands = append(cands, commands.Candidate{
			Display: convIcon(c.Type) + " " + c.Name,
			Insert:  c.Name,
			Group:   "Global",
		})
	}
	return cands
}

func (m *Model) formatConvList() string {
	items := m.convList.allItems()
	if len(items) == 0 {
		return "No conversations."
	}
	var b strings.Builder
	b.WriteString("Conversations (use /cd <name> to switch):\n")
	for _, c := range items {
		b.WriteString(fmt.Sprintf("  %s %s\n", convIcon(c.Type), c.Name))
	}
	return strings.TrimRight(b.String(), "\n")
}

// --- /users -----------------------------------------------------------------

// --- /users ------------------------------------------------------------------

// cmdUsers lists the members of the current conversation. It uses the members
// already loaded on conversation switch, falling back to an async fetch.
func (m *Model) cmdUsers() tea.Cmd {
	conv := m.convList.SelectedConv()
	if conv == nil {
		m.showLocalOutput("No conversation selected.")
		return nil
	}
	if len(m.members) > 0 {
		m.showLocalOutput(formatUsers(conv.Name, m.members))
		return nil
	}
	convID, name, client := conv.ID, conv.Name, m.client
	return func() tea.Msg {
		ms, err := client.FetchMembers(convID)
		if err != nil {
			return localOutputMessage{text: "Failed to load members: " + err.Error()}
		}
		names := make([]string, 0, len(ms))
		for _, mm := range ms {
			if mm.Name != "" {
				names = append(names, mm.Name)
			}
		}
		return localOutputMessage{text: formatUsers(name, names)}
	}
}

func formatUsers(convName string, names []string) string {
	if len(names) == 0 {
		return fmt.Sprintf("No members found for %q.", convName)
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Members of %s (%d):\n", convName, len(sorted)))
	for _, n := range sorted {
		b.WriteString("  @" + n + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// --- /emojis -----------------------------------------------------------------

// formatEmojiList renders emojis matching the (optional) filter, in rows. The
// inline ":name" picker is the way to insert one; this is for discovery.
func formatEmojiList(filter string) string {
	matches := emojiMatches(filter, 60)
	if len(matches) == 0 {
		return "No emojis matching: " + filter
	}
	var b strings.Builder
	if filter == "" {
		b.WriteString("Emojis (type :name in a message to insert one):\n")
	} else {
		b.WriteString(fmt.Sprintf("Emojis matching %q (type :name to insert):\n", filter))
	}
	const perRow = 6
	for i, e := range matches {
		b.WriteString(e.Glyph + " :" + e.Name + ":")
		if (i+1)%perRow == 0 {
			b.WriteString("\n")
		} else {
			b.WriteString("   ")
		}
	}
	return strings.TrimRight(b.String(), " \n")
}

// --- /help -------------------------------------------------------------------

// formatHelp lists all available commands grouped by their group label, with
// the client-side [Global] group first. It uses the loaded command tree and
// falls back to the flat command list for any commands not in the tree.
func (m *Model) formatHelp() string {
	type cmd struct{ name, short string }
	groups := map[string][]cmd{}
	seen := map[string]bool{}
	var order []string
	add := func(group, name, short string) {
		if group == "" {
			group = "Other"
		}
		if _, ok := groups[group]; !ok {
			order = append(order, group)
		}
		groups[group] = append(groups[group], cmd{name, short})
		seen[name] = true
	}

	if m.reg != nil {
		for _, n := range m.reg.Tree() {
			g := n.Group
			if n.Local {
				g = "Global"
			}
			add(g, n.Name, n.Short)
		}
		for _, c := range m.reg.List() {
			if !seen[c.Name] {
				add(c.Group, c.Name, c.Short)
			}
		}
	}

	// Global first, then the rest alphabetically.
	sort.SliceStable(order, func(i, j int) bool {
		if order[i] == "Global" {
			return true
		}
		if order[j] == "Global" {
			return false
		}
		return order[i] < order[j]
	})

	var b strings.Builder
	b.WriteString("Available commands:\n")
	for _, g := range order {
		b.WriteString("\n" + g + ":\n")
		cmds := groups[g]
		sort.Slice(cmds, func(i, j int) bool { return cmds[i].name < cmds[j].name })
		for _, c := range cmds {
			b.WriteString(fmt.Sprintf("  /%-12s %s\n", c.name, c.short))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
