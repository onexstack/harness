// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	"code.feizaonet.com/ai/harness/internal/harness/onex"
)

// Sender labels in the platform-agent transcript.
const (
	platformAgentBotName   = "OneX"
	platformAgentUserName  = "you"
	platformAgentThinkName = "思考"
	platformAgentToolName  = "tool"
)

// platformAgentQuietEvents are event types the platform sends on ordinary runs
// that this client does not model and that have nothing to show: `source` is
// the run's citation list, which the answer already reflects. They are ignored
// rather than reported, or every conversation would carry a line reading
// "未识别的事件" ("unrecognized event") — the notice exists for events that
// genuinely surprise us.
var platformAgentQuietEvents = map[string]bool{"source": true}

// Messages the run goroutine and the session creator hand back to the program.
type (
	platformAgentEventMessage   struct{ evt onex.Event }
	platformAgentEndErrMessage  struct{ err error }
	platformAgentSessionMessage struct {
		id  string
		err error
	}
)

// PlatformAgentModel is the interactive counterpart of `harness agent ask`: one
// platform session, many turns.
//
// It is the same composition as [AgentModel] — transcript, input box, spinner —
// with the source of events swapped: that one reads a local Agent SDK bridge,
// this one reads the platform's run stream through [onex.Client]. Reusing the
// session ID for every turn is what makes it a conversation: the platform keeps
// the history for that ID, so no transcript has to be replayed upstream.
type PlatformAgentModel struct {
	client *onex.Client

	view  *MessageView
	input *InputBox

	width  int
	height int

	sessionID string
	creating  bool

	busy     bool // a turn is streaming
	stopping bool // the user asked to stop; waiting for the stream to end
	stopped  bool // the platform said the run ended stopped

	// cancel ends the local side of the stream; runID is what StopRun needs to
	// end the work upstream. They are separate because cancelling the context
	// only stops the rendering — see onex.Client.StopRun.
	cancel context.CancelFunc
	runID  string

	events chan tea.Msg
	done   chan struct{}

	usage  onex.Usage
	steps  map[string]bool
	answer bool // an answer delta has been appended this turn

	spinner spinner.Model
}

// RunPlatformAgent launches the interactive platform chat and blocks until the
// user quits. sessionID is created by the caller so that a credential or
// platform failure is reported as an ordinary command error, before the
// alternate screen is entered.
func RunPlatformAgent(client *onex.Client, sessionID string, streams genericiooptions.IOStreams) error {
	m := newPlatformAgentModel(client, sessionID)
	defer m.shutdown()

	p := tea.NewProgram(m, tea.WithInput(streams.In), tea.WithOutput(streams.Out))
	_, err := p.Run()
	return err
}

func newPlatformAgentModel(client *onex.Client, sessionID string) *PlatformAgentModel {
	m := &PlatformAgentModel{
		client:    client,
		view:      newMessageView(),
		input:     newInputBox([]string{"/new", "/clear", "/help", "/exit", "/quit"}),
		spinner:   spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(promptStyle)),
		sessionID: sessionID,
		events:    nil,
		done:      make(chan struct{}),
		steps:     make(map[string]bool),
	}
	m.view.setConv("OneX 助手")
	// The user's own turns render as right-aligned bubbles, as they do in
	// `harness chat`; the assistant's stays a left-aligned Markdown block.
	m.view.setSelf(platformAgentUserName)
	return m
}

func (m *PlatformAgentModel) Init() tea.Cmd { return nil }

func (m *PlatformAgentModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case platformAgentEventMessage:
		m.handleEvent(msg.evt)
		return m, m.waitForEvent()

	case platformAgentEndErrMessage:
		m.finishRun(msg.err)
		return m, nil

	case platformAgentSessionMessage:
		m.creating = false
		if msg.err != nil {
			m.appendTool("⚠ 新建会话失败：" + msg.err.Error())
			return m, nil
		}
		m.sessionID = msg.id
		m.view.clear()
		m.appendTool("已开始新会话（" + shortID(m.sessionID) + "）")
		return m, nil

	case spinner.TickMsg:
		if !m.busy {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tea.KeyPressMsg:
		return m, m.handleKey(msg)

	case tea.MouseWheelMsg:
		switch msg.Mouse().Button {
		case tea.MouseWheelUp:
			m.view.scrollUp(3)
		case tea.MouseWheelDown:
			m.view.scrollDown(3)
		}
	}
	return m, nil
}

func (m *PlatformAgentModel) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case isQuit(msg):
		if m.busy {
			m.stopRun()
			return nil
		}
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

// submit sends the current input as the next turn, or handles a local command.
func (m *PlatformAgentModel) submit() tea.Cmd {
	text := strings.TrimSpace(m.input.Text())
	if text == "" {
		return nil
	}
	m.input.pushHistory(text)
	m.input.Clear()

	switch text {
	case "/exit", "/quit", "exit", "quit":
		return tea.Quit
	case "/clear":
		m.view.clear()
		return nil
	case "/help":
		m.appendTool("Enter 发送 · Shift+Enter/Ctrl+J 换行 · PgUp/PgDn 滚动 · Ctrl+L 清屏 · Ctrl+C 停止/退出\n" +
			"/new 新建会话 · /exit 退出")
		return nil
	case "/new":
		if m.busy {
			m.appendTool("运行中不能新建会话：先按 Ctrl+C 停止本次运行")
			return nil
		}
		return m.newSession()
	}
	if strings.HasPrefix(text, "/") {
		m.appendTool("未知命令：" + text + "（/help 查看可用命令）")
		return nil
	}
	if m.creating {
		m.appendTool("正在创建会话，请稍候…")
		return nil
	}
	if m.sessionID == "" {
		m.appendTool("还没有会话：请先执行 /new")
		return nil
	}

	m.view.appendMessage(ChatMessage{
		SenderName: platformAgentUserName,
		Content:    text,
		Time:       time.Now(),
	})
	return m.startRun(text)
}

// startRun streams one turn through a channel, which is the only way to feed a
// blocking callback into a Bubble Tea update loop.
func (m *PlatformAgentModel) startRun(text string) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan tea.Msg, 64)
	m.cancel = cancel
	m.events = ch
	m.busy = true
	m.stopping = false
	m.stopped = false
	m.answer = false
	m.steps = make(map[string]bool)

	sessionID := m.sessionID
	go func() {
		defer close(ch)
		err := m.client.SendMessage(ctx, sessionID, text, func(evt onex.Event) error {
			select {
			case ch <- platformAgentEventMessage{evt: evt}:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			case <-m.done:
				return context.Canceled
			}
		})
		select {
		case ch <- platformAgentEndErrMessage{err: err}:
		case <-m.done:
		}
	}()
	return tea.Batch(m.waitForEvent(), m.spinner.Tick)
}

func (m *PlatformAgentModel) waitForEvent() tea.Cmd {
	ch := m.events
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return platformAgentEndErrMessage{}
		}
		return msg
	}
}

// finishRun clears the turn state and reports whatever went wrong, except a
// cancellation the user asked for.
func (m *PlatformAgentModel) finishRun(err error) {
	stopped := m.stopping || m.stopped
	m.busy = false
	m.stopping = false
	m.stopped = false
	m.events = nil
	m.runID = ""
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	switch {
	case stopped:
		m.appendTool("⏹ 已停止")
	case err != nil && !errors.Is(err, context.Canceled):
		m.appendTool("⚠ " + err.Error())
	}
}

// stopRun cancels the stream and, when the platform has told us the run's ID,
// ends the run itself: a disconnect stops the rendering, not the work.
//
// It appends nothing. The stop is reported once, by finishRun, when the stream
// has actually ended — a notice written here would appear above deltas that were
// already in flight, making a stopped answer look like one that continued.
func (m *PlatformAgentModel) stopRun() {
	if m.stopping {
		return
	}
	if m.cancel != nil {
		m.cancel()
	}
	m.stopping = true
	if id := m.runID; id != "" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), auth.DefaultTimeout)
			defer cancel()
			_ = m.client.StopRun(ctx, id)
		}()
	}
}

// shutdown releases the stream and stops any run still in flight, so quitting
// the TUI does not leave work on the account's allowance.
func (m *PlatformAgentModel) shutdown() {
	select {
	case <-m.done:
		return
	default:
	}
	close(m.done)
	if m.cancel != nil {
		m.cancel()
	}
	if id := m.runID; id != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = m.client.StopRun(ctx, id)
	}
}

// newSession opens a fresh conversation. The old one stays on the platform —
// it belongs to the account — but this UI stops following it.
func (m *PlatformAgentModel) newSession() tea.Cmd {
	m.creating = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), auth.DefaultTimeout)
		defer cancel()
		id, err := m.client.CreateSession(ctx)
		return platformAgentSessionMessage{id: id, err: err}
	}
}

// handleEvent folds one platform event into the transcript.
func (m *PlatformAgentModel) handleEvent(evt onex.Event) {
	if evt.RunID != "" {
		m.runID = evt.RunID
	}
	// After a cancel, deltas already in flight would keep writing into the
	// transcript below the point the user stopped reading. The turn ends when the
	// stream does — final and error are still folded in so the turn is reported.
	if m.stopping {
		switch evt.Type {
		case onex.EventDelta, onex.EventStep, onex.EventUsage, onex.EventImage, "source":
			return
		}
	}
	switch evt.Type {
	case onex.EventDelta:
		if evt.Text == "" {
			return
		}
		if evt.Reasoning {
			m.view.appendTypedChunk(platformAgentThinkName, evt.Text, "tool")
			return
		}
		m.answer = true
		m.view.appendChunk(platformAgentBotName, evt.Text)

	case onex.EventStep:
		for _, step := range evt.Steps {
			key := step.ID + "|" + step.Status
			if m.steps[key] {
				continue
			}
			m.steps[key] = true
			m.appendTool(formatStep(step))
		}

	case onex.EventUsage:
		if evt.Usage != nil {
			m.usage = *evt.Usage
		}

	case onex.EventImage:
		for _, img := range evt.Images {
			label := firstNonEmpty(img.Name, img.ObjectKey, img.AssetID, "图片")
			m.appendTool("🖼 " + label)
		}

	case onex.EventInterrupt:
		m.appendTool(interruptNotice(evt.Interrupt))
		// The CLI has no approve call, so a paused run can only be ended. Leaving
		// it parked would keep spending the account's allowance for an answer
		// nobody is going to give.
		m.stopRun()

	case onex.EventFinal:
		if evt.Text != "" && !m.answer {
			m.answer = true
			m.view.appendChunk(platformAgentBotName, evt.Text)
		}
		if evt.Stopped {
			m.stopped = true
		}

	case onex.EventError:
		m.appendTool("⚠ " + evt.Error)

	default:
		if !evt.Known() && !platformAgentQuietEvents[evt.Type] {
			m.appendTool("⋯ 未识别的事件：" + evt.Type)
		}
	}
}

func (m *PlatformAgentModel) appendTool(text string) {
	m.view.appendMessage(ChatMessage{
		SenderName:  platformAgentToolName,
		ContentType: "tool",
		Content:     text,
		Time:        time.Now(),
	})
}

func (m *PlatformAgentModel) View() tea.View {
	v := tea.NewView(m.renderString())
	v.AltScreen = true
	// Wheel scrolling only arrives when the program asks for it.
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "harness agent"
	return v
}

func (m *PlatformAgentModel) renderString() string {
	if m.width == 0 {
		return "Loading…"
	}

	const statusH = 1
	const helpH = 1
	contentH := max(m.height-statusH-helpH-m.input.displayLines(), 3)

	m.view.setSize(m.width, contentH)
	m.view.setFocused(false)
	m.input.setSize(m.width)

	msgPane := lipgloss.NewStyle().
		Width(m.width).MaxWidth(m.width).
		Height(contentH).MaxHeight(contentH).
		Render(m.view.view())

	return msgPane + "\n" + m.statusBar() + "\n" + m.input.view() + "\n" +
		helpStyle.Render("Enter:发送  Shift+Enter/Ctrl+J:换行  PgUp/PgDn:滚动  Ctrl+L:清屏  Ctrl+C:停止/退出  /new:新会话")
}

func (m *PlatformAgentModel) statusBar() string {
	badge := focusedTitleStyle.Render(" AGENT ")

	var state string
	switch {
	case m.stopping:
		state = m.spinner.View() + " " + promptStyle.Render("stopping")
	case m.busy:
		state = m.spinner.View() + " " + promptStyle.Render("working")
	case m.creating:
		state = m.spinner.View() + " " + promptStyle.Render("creating session")
	default:
		state = successStyle.Render("● idle")
	}

	right := mutedStyle.Render("session " + shortID(m.sessionID))
	if m.usage.TotalTokens > 0 {
		right += mutedStyle.Render(fmt.Sprintf(" · %d tok", m.usage.TotalTokens))
	}

	left := badge + " " + state
	gap := max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)
	return left + strings.Repeat(" ", gap) + right
}

// shortID abbreviates a session ID for the status bar; the full value is never
// useful to read, and the transcript header already names the conversation.
func shortID(id string) string {
	if id == "" {
		return "—"
	}
	return truncate(id, 8)
}

func formatStep(step onex.Step) string {
	parts := []string{"⚙ " + firstNonEmpty(step.Name, "tool")}
	if step.Status != "" {
		parts = append(parts, step.Status)
	}
	if step.DurationMs > 0 {
		parts = append(parts, fmt.Sprintf("%.1fs", float64(step.DurationMs)/1000))
	}
	if step.Tokens > 0 {
		parts = append(parts, fmt.Sprintf("%d tok", step.Tokens))
	}
	line := strings.Join(parts, " · ")
	if result := strings.TrimSpace(step.Result); result != "" {
		line += " — " + truncate(strings.Join(strings.Fields(result), " "), 100)
	}
	return line
}

func interruptNotice(in *onex.Interrupt) string {
	if in == nil {
		return "⏸ 运行暂停（CLI 暂不支持继续，将结束本次运行）"
	}
	switch in.Kind {
	case "question":
		return "❓ 助手提问：" + firstNonEmpty(in.Question, "（无内容）") +
			"\n   CLI 暂不支持回答，将结束本次运行"
	case "permission":
		return "🔐 需要授权：" + firstNonEmpty(in.Tool, "工具") +
			"\n   CLI 暂不支持批准，将结束本次运行"
	default:
		return "⏸ 运行暂停（" + in.Kind + "，CLI 暂不支持继续，将结束本次运行）"
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
