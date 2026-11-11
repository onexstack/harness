// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/onex"
)

func lastMessage(t *testing.T, m *PlatformAgentModel) ChatMessage {
	t.Helper()
	require.NotEmpty(t, m.view.messages)
	return m.view.messages[len(m.view.messages)-1]
}

// Reasoning and the answer are different things on screen: the first is muted
// and pre-formatted, the second is Markdown.
func TestReasoningAndAnswerRenderDifferently(t *testing.T) {
	m := newPlatformAgentModel(nil, "sess-1")

	m.handleEvent(onex.Event{Type: onex.EventDelta, Text: "先查课程", Reasoning: true})
	message := lastMessage(t, m)
	assert.Equal(t, "tool", message.ContentType)
	assert.Equal(t, platformAgentThinkName, message.SenderName)
	assert.Equal(t, "先查课程", message.content())

	m.handleEvent(onex.Event{Type: onex.EventDelta, Text: "## 答案"})
	message = lastMessage(t, m)
	assert.Equal(t, "", message.ContentType, "the answer renders as bot Markdown")
	assert.Equal(t, platformAgentBotName, message.SenderName)
	assert.True(t, m.answer)
}

// A final that carries the whole answer is only rendered when nothing was
// streamed — otherwise the transcript would show the answer twice.
func TestFinalTextIsOnlyUsedWhenNothingStreamed(t *testing.T) {
	t.Run("no deltas", func(t *testing.T) {
		m := newPlatformAgentModel(nil, "sess-1")
		m.handleEvent(onex.Event{Type: onex.EventFinal, Text: "完整回答"})
		assert.Equal(t, "完整回答", lastMessage(t, m).content())
	})

	t.Run("after deltas", func(t *testing.T) {
		m := newPlatformAgentModel(nil, "sess-1")
		m.handleEvent(onex.Event{Type: onex.EventDelta, Text: "片段"})
		m.handleEvent(onex.Event{Type: onex.EventFinal, Text: "片段"})
		assert.Len(t, m.view.messages, 1)
		assert.Equal(t, "片段", lastMessage(t, m).content())
	})
}

// The server repeats the step log on every step event; the transcript must show
// each state once, not once per event.
func TestStepsAreDeduplicatedByIDAndStatus(t *testing.T) {
	m := newPlatformAgentModel(nil, "sess-1")
	step := onex.Step{ID: "s1", Name: "search_courses", Status: "running", DurationMs: 1200, Tokens: 42}

	m.handleEvent(onex.Event{Type: onex.EventStep, Steps: []onex.Step{step}})
	m.handleEvent(onex.Event{Type: onex.EventStep, Steps: []onex.Step{step}})
	m.handleEvent(onex.Event{Type: onex.EventStep, Steps: []onex.Step{{ID: "s1", Name: "search_courses", Status: "done"}}})

	require.Len(t, m.view.messages, 2, "running twice is one line; done is a new state")
	assert.Contains(t, m.view.messages[0].content(), "search_courses")
	assert.Contains(t, m.view.messages[0].content(), "1.2s")
	assert.Contains(t, m.view.messages[0].content(), "42 tok")
	assert.Contains(t, m.view.messages[1].content(), "done")
}

func TestUsageReachesTheStatusBar(t *testing.T) {
	m := newPlatformAgentModel(nil, "sess-1")
	m.width = 120

	m.handleEvent(onex.Event{Type: onex.EventUsage, Usage: &onex.Usage{TotalTokens: 1234}})

	assert.EqualValues(t, 1234, m.usage.TotalTokens)
	assert.Contains(t, m.statusBar(), "1234 tok")
}

// The CLI cannot answer either kind of pause, so the notice has to say what the
// pause was and that the run is ending.
func TestInterruptNoticeNamesThePause(t *testing.T) {
	assert.Contains(t, interruptNotice(&onex.Interrupt{Kind: "question", Question: "要哪门课？"}), "要哪门课？")
	assert.Contains(t, interruptNotice(&onex.Interrupt{Kind: "permission", Tool: "web_search"}), "web_search")
	assert.Contains(t, interruptNotice(nil), "暂停")

	m := newPlatformAgentModel(nil, "sess-1")
	m.handleEvent(onex.Event{Type: onex.EventInterrupt, Interrupt: &onex.Interrupt{Kind: "permission", Tool: "web_search"}})
	assert.True(t, m.stopping, "a paused run is ended rather than left running")
}

func TestUnknownEventsAreSurfacedNotDropped(t *testing.T) {
	m := newPlatformAgentModel(nil, "sess-1")

	m.handleEvent(onex.Event{Type: "suspended"})

	assert.Contains(t, lastMessage(t, m).content(), "suspended")
}

// `source` arrives on every ordinary run and has nothing to show, so reporting
// it would put a "未识别的事件" ("unrecognized event") line in every conversation.
func TestSourceEventsStayQuiet(t *testing.T) {
	m := newPlatformAgentModel(nil, "sess-1")

	m.handleEvent(onex.Event{Type: "source"})

	assert.Empty(t, m.view.messages)
}

func TestStatusBarFillsTheWidth(t *testing.T) {
	m := newPlatformAgentModel(nil, "sess-1")
	m.width = 100

	bar := m.statusBar()

	assert.Contains(t, bar, "AGENT")
	assert.Contains(t, bar, "session sess-1")
	assert.Equal(t, 100, lipgloss.Width(bar), "left and right halves must not run together")
}

func TestFormatStep(t *testing.T) {
	got := formatStep(onex.Step{
		Name:       "search",
		Status:     "done",
		DurationMs: 2500,
		Tokens:     7,
		Result:     strings.Repeat("x", 200),
	})

	assert.Contains(t, got, "⚙ search")
	assert.Contains(t, got, "done")
	assert.Contains(t, got, "2.5s")
	assert.Contains(t, got, "7 tok")
	assert.LessOrEqual(t, len([]rune(strings.SplitN(got, "— ", 2)[1])), 100)
}

func TestShortID(t *testing.T) {
	assert.Equal(t, "—", shortID(""))
	assert.Equal(t, "abcdefgh", shortID("abcdefgh-1234"))
	assert.Equal(t, "abc", shortID("abc"))
}
