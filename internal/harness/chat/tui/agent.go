// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"fmt"
	"io"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"code.feizaonet.com/ai/harness/internal/harness/chat/agent"
)

const (
	// agentBotName is the sender label for assistant output in the transcript.
	agentBotName = "Claude"
	// agentUserName is the sender label for the user's own prompts.
	agentUserName = "you"
	// agentToolName is the sender label for tool-call lines.
	agentToolName = "tool"
)

// agentStreamMessage delivers one SDK event from the blocking bridge reader.
type agentStreamMessage struct{ evt agent.Event }

// agentEOFMessage signals the bridge stream ended (normally or with an error).
type agentEOFMessage struct{ err error }

// AgentModel is a focused Bubble Tea TUI for an Agent SDK session: a scrollable
// transcript (MessageView) plus a readline input box (InputBox). It reuses the
// chat TUI's message/input components and drops the IM-only panels (conversation
// sidebar, palette, search) that do not apply to a single coding-agent session.
type AgentModel struct {
	bridge *agent.Bridge
	view   *MessageView
	input  *InputBox

	width  int
	height int

	sessionID string
	busy      bool // a turn is streaming
	spinner   spinner.Model
	err       error
}

func newAgentModel(b *agent.Bridge) *AgentModel {
	m := &AgentModel{
		bridge:  b,
		view:    newMessageView(),
		input:   newInputBox(nil),
		spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(promptStyle)),
	}
	m.view.setConv("agent session")
	return m
}

// RunAgent launches the interactive agent TUI. It blocks until the user quits
// (Ctrl+C or "/exit") and returns the program's exit error, if any.
func RunAgent() error {
	b, err := agent.StartBridge()
	if err != nil {
		return err
	}
	defer b.Close()

	p := tea.NewProgram(newAgentModel(b))
	_, err = p.Run()
	return err
}

func (m *AgentModel) Init() tea.Cmd {
	return m.waitForEvent()
}

// waitForEvent blocks on the next bridge event in a tea.Cmd goroutine, exactly
// like the IM model's waitForFrame does over its websocket channel.
func (m *AgentModel) waitForEvent() tea.Cmd {
	return func() tea.Msg {
		evt, err := m.bridge.Next()
		if err != nil {
			return agentEOFMessage{err}
		}
		return agentStreamMessage{evt}
	}
}

func (m *AgentModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case agentStreamMessage:
		m.handleEvent(msg.evt)
		return m, m.waitForEvent()

	case agentEOFMessage:
		if msg.err != nil && msg.err != io.EOF {
			m.err = msg.err
		}
		return m, nil

	case spinner.TickMsg:
		// Only animate while a turn is streaming; re-arm the tick via Update.
		if !m.busy {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tea.KeyPressMsg:
		return m, m.handleKey(msg)
	}
	return m, nil
}

func (m *AgentModel) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case isQuit(msg):
		return tea.Quit
	case isNewlineKey(msg):
		m.input.InsertRune('\n')
	case isEnter(msg):
		if !m.busy {
			return m.submit()
		}
	case isPgUp(msg):
		m.view.scrollUp(m.view.visibleLines())
	case isPgDown(msg):
		m.view.scrollDown(m.view.visibleLines())
	case isCtrlL(msg):
		m.view.clear()
	default:
		m.input.handleKey(msg)
	}
	return nil
}

// submit sends the current input as the next agent prompt.
func (m *AgentModel) submit() tea.Cmd {
	text := strings.TrimSpace(m.input.Text())
	m.input.pushHistory(text)
	m.input.Clear()
	if text == "" {
		return nil
	}
	switch text {
	case "/exit", "/quit", "exit", "quit":
		return tea.Quit
	}
	if err := m.bridge.Send(text, m.sessionID); err != nil {
		m.err = err
		return nil
	}
	m.busy = true
	m.view.appendMessage(ChatMessage{
		SenderName: agentUserName,
		Content:    text,
		Time:       time.Now(),
	})
	// Arm the spinner: the first TickMsg advances a frame and re-arms via Update.
	return m.spinner.Tick
}

// handleEvent folds one SDK event into the transcript.
func (m *AgentModel) handleEvent(evt agent.Event) {
	switch evt.Type {
	case "fatal":
		m.err = fmt.Errorf("%s", evt.Detail)
		m.busy = false
		m.view.appendMessage(ChatMessage{
			SenderName:  agentToolName,
			ContentType: "tool",
			Content:     "⚠ " + evt.Detail,
			Time:        time.Now(),
		})
	case "assistant":
		for _, b := range evt.AssistantBlocks() {
			switch b.Type {
			case "text":
				m.view.appendChunk(agentBotName, b.Text)
			case "tool_use":
				m.view.appendMessage(ChatMessage{
					SenderName:  agentToolName,
					ContentType: "tool",
					Content:     "⚙ " + b.Name + " " + truncate(b.Input, 120),
					Time:        time.Now(),
				})
			}
		}
	case "turn_done":
		m.busy = false
		if evt.SessionID != "" {
			m.sessionID = evt.SessionID
		}
	}
}

func (m *AgentModel) View() tea.View {
	v := tea.NewView(m.renderString())
	v.AltScreen = true
	return v
}

func (m *AgentModel) renderString() string {
	if m.width == 0 {
		return "Loading…"
	}

	const statusH = 1
	const helpH = 1
	contentH := m.height - statusH - helpH - m.input.displayLines()
	if contentH < 3 {
		contentH = 3
	}

	m.view.setSize(m.width, contentH)
	m.view.setFocused(false)
	m.input.setSize(m.width)

	msgPane := lipgloss.NewStyle().
		Width(m.width).MaxWidth(m.width).
		Height(contentH).MaxHeight(contentH).
		Render(m.view.view())

	return msgPane + "\n" + m.statusBar() + "\n" + m.input.view() + "\n" +
		helpStyle.Render("Enter:发送  Shift+Enter/Ctrl+J:换行  PgUp/PgDn:滚动  Ctrl+L:清屏  Ctrl+C:退出")
}

// statusBar renders the badge, idle/working state, and session/permission hint.
func (m *AgentModel) statusBar() string {
	badge := focusedTitleStyle.Render(" AGENT ")

	var state string
	if m.busy {
		state = m.spinner.View() + " " + promptStyle.Render("working")
	} else {
		state = successStyle.Render("● idle")
	}

	right := mutedStyle.Render("bypass-permissions")
	if m.sessionID != "" {
		right = mutedStyle.Render("session " + m.sessionID)
	}

	left := badge + " " + state
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}
