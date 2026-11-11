// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package display

import (
	"strings"
	"testing"

	"github.com/onexstack/onexai/pkg/agentcli"
)

func TestRenderEvent(t *testing.T) {
	decode := func(t *testing.T, line string) agentcli.Event {
		t.Helper()
		ev, ok := agentcli.Decode(line)
		if !ok {
			t.Fatalf("the fixture does not decode: %s", line)
		}
		return ev
	}

	// An assistant text block is shown.
	ev := decode(t, `{"type":"assistant","message":{"content":[{"type":"text","text":"looking around"}]}}`)
	if got := RenderEvent(ev); !strings.Contains(got, "looking around") {
		t.Errorf("RenderEvent(text) = %q, want the assistant's text", got)
	}

	// A tool call is rendered from its decoded input.
	ev = decode(t, `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"go build ./..."}}]}}`)
	if got := RenderEvent(ev); !strings.Contains(got, "go build ./...") {
		t.Errorf("RenderEvent(tool_use) = %q, want the command in it", got)
	}

	// A tool result is rendered from its text.
	ev = decode(t, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"build ok"}]}}`)
	if got := RenderEvent(ev); !strings.Contains(got, "build ok") {
		t.Errorf("RenderEvent(tool_result) = %q, want the result in it", got)
	}

	// Events with nothing to show render nothing rather than an empty line.
	if got := RenderEvent(decode(t, `{"type":"result","subtype":"success","result":"done"}`)); got != "" {
		t.Errorf("RenderEvent(result) = %q, want nothing to show", got)
	}
	ev = decode(t, `{"type":"assistant","message":{"content":[{"type":"text","text":"   "}]}}`)
	if got := RenderEvent(ev); got != "" {
		t.Errorf("RenderEvent(blank text) = %q, want nothing to show", got)
	}

	// A tool input that will not decode still shows the call by name: an
	// unreadable argument list must not make the tool vanish from the stream.
	ev = decode(t, `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Task","input":"oops"}]}}`)
	if got := RenderEvent(ev); !strings.Contains(got, "Task") {
		t.Errorf("RenderEvent(unparseable input) = %q, want the tool still shown", got)
	}
}

func TestRenderEventDropsInternalTokens(t *testing.T) {
	decode := func(t *testing.T, line string) agentcli.Event {
		t.Helper()
		ev, ok := agentcli.Decode(line)
		if !ok {
			t.Fatalf("the fixture does not decode: %s", line)
		}
		return ev
	}

	const marker = "<harness-done/>"

	// A drop token is a signal the caller's prompt asked for, not prose:
	// rendering it would put an internal token in front of an operator.
	ev := decode(t, `{"type":"assistant","message":{"content":[{"type":"text","text":"wrapping up\n<harness-done/>\n"}]}}`)
	got := RenderEvent(ev, marker)
	if strings.Contains(got, marker) {
		t.Errorf("RenderEvent() = %q, want the token dropped", got)
	}
	if !strings.Contains(got, "wrapping up") {
		t.Errorf("RenderEvent() = %q, want the text around the token kept", got)
	}

	// A block that was nothing but the token has nothing left to show.
	ev = decode(t, `{"type":"assistant","message":{"content":[{"type":"text","text":"<harness-done/>"}]}}`)
	if got := RenderEvent(ev, marker); got != "" {
		t.Errorf("RenderEvent(token only) = %q, want nothing to show", got)
	}

	// Without the token named, nothing is dropped: the caller decides what is
	// internal to it.
	ev = decode(t, `{"type":"assistant","message":{"content":[{"type":"text","text":"<harness-done/>"}]}}`)
	if got := RenderEvent(ev); !strings.Contains(got, marker) {
		t.Errorf("RenderEvent() = %q, want the text untouched when no token is named", got)
	}
}
