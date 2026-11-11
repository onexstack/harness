// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package onex_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	"code.feizaonet.com/ai/harness/internal/harness/onex"
)

// sseServer answers any request with the given stream, recording the last path.
//
// It flushes after each line, because that is what makes the bytes arrive as a
// stream rather than as one buffer at the end — which is the difference this
// client's incremental parse depends on.
func sseServer(t *testing.T, lines []string) (*onex.Client, *string) {
	t.Helper()

	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for _, line := range lines {
			fmt.Fprint(w, line)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	t.Cleanup(srv.Close)

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: srv.URL})
	require.NoError(t, err)

	client, err := onex.New(gw, auth.NewAnonymous())
	require.NoError(t, err)
	return client, &path
}

func TestCreateSessionReadsTheIdentifier(t *testing.T) {
	var path, method string
	client := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		path, method = r.URL.Path, r.Method
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"sessionID":"sess-abc"}`)
	})

	id, err := client.CreateSession(t.Context())
	require.NoError(t, err)

	assert.Equal(t, "sess-abc", id)
	assert.Equal(t, "/onex/agent/v1/sessions", path)
	assert.Equal(t, http.MethodPost, method, "creating is a write; a GET would be the list route")
}

// A session created without an identifier is a failure, not an empty-string
// session that every later call would address.
func TestCreateSessionWithoutAnIdentifierIsAnError(t *testing.T) {
	client := clientFor(t, jsonReply(http.StatusOK, `{}`))

	_, err := client.CreateSession(t.Context())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "sessionID")
}

// The stream is decoded event by event, and the events carry what the renderer
// needs.
func TestSendMessageDecodesTheEventStream(t *testing.T) {
	client, path := sseServer(t, []string{
		":heartbeat\n", // a transport comment, not an event
		"\n",           // the separator between events
		`data: {"type":"step","runID":"run-1","steps":[{"name":"kb_search","status":"ok","durationMs":12}]}` + "\n",
		"data:{\"type\":\"delta\",\"runID\":\"run-1\",\"text\":\"你好\"}\n", // no space after the colon
		`data: {"type":"delta","runID":"run-1","text":"，world","reasoning":true}` + "\n",
		`data: {"type":"final","runID":"run-1","text":"你好，world","usage":{"totalTokens":42,"calls":3}}` + "\n",
	})

	var got []onex.Event
	err := client.SendMessage(t.Context(), "sess-abc", "你好", func(e onex.Event) error {
		got = append(got, e)
		return nil
	})
	require.NoError(t, err)

	assert.Equal(t, "/onex/agent/v1/sessions/sess-abc/messages", *path)
	require.Len(t, got, 4, "comments and separators are not events")

	assert.Equal(t, onex.EventStep, got[0].Type)
	require.Len(t, got[0].Steps, 1)
	assert.Equal(t, "kb_search", got[0].Steps[0].Name)
	assert.Equal(t, int64(12), got[0].Steps[0].DurationMs)

	assert.Equal(t, "你好", got[1].Text, "the data prefix is accepted with or without its space")

	assert.Equal(t, "，world", got[2].Text)
	assert.True(t, got[2].Reasoning, "reasoning is a delta that renders differently, not a different event")

	final := got[3]
	assert.True(t, final.Terminal())
	require.NotNil(t, final.Usage)
	assert.Equal(t, int64(42), final.Usage.TotalTokens)
	assert.Equal(t, int64(3), final.Usage.Calls)
	assert.Equal(t, "run-1", final.RunID, "the run id is on every event, so a client that missed the first still has it")
}

// A data line that is not JSON stops the run rather than being skipped.
//
// Skipping would show a conversation with a silent hole in it, and the cause — a
// shape that changed — would appear nowhere.
func TestAnUnreadableEventEndsTheRun(t *testing.T) {
	client, _ := sseServer(t, []string{
		`data: {"type":"delta","text":"ok"}` + "\n",
		`data: this is not json` + "\n",
	})

	var count int
	err := client.SendMessage(t.Context(), "sess-abc", "hi", func(onex.Event) error {
		count++
		return nil
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "解析流事件失败")
	assert.Equal(t, 1, count, "the events before the bad line were delivered")
}

// The callback's error ends the stream, which is how a renderer stops one it has
// seen enough of.
func TestTheCallbackCanEndTheStream(t *testing.T) {
	client, _ := sseServer(t, []string{
		`data: {"type":"delta","text":"one"}` + "\n",
		`data: {"type":"delta","text":"two"}` + "\n",
		`data: {"type":"final"}` + "\n",
	})

	stop := fmt.Errorf("够了")
	var got []string
	err := client.SendMessage(t.Context(), "sess-abc", "hi", func(e onex.Event) error {
		got = append(got, e.Text)
		if len(got) == 1 {
			return stop
		}
		return nil
	})

	assert.ErrorIs(t, err, stop)
	assert.Equal(t, []string{"one"}, got, "nothing after the refusal is read")
}

// A platform refusal on the stream is decoded, not reported as a broken stream.
//
// The interesting case is the machine scope: the route is opened to machines, so
// a 403 means this deployment's `auth.machine-paths` does not carry it, and the
// caller can say so instead of showing an empty conversation.
func TestARefusedStreamIsAPlatformError(t *testing.T) {
	client := clientFor(t, jsonReply(http.StatusForbidden,
		`{"code":"`+auth.CodeMachineScope+`","message":"nope"}`))

	err := client.SendMessage(t.Context(), "sess-abc", "hi", func(onex.Event) error { return nil })

	require.Error(t, err)
	assert.True(t, onex.IsMachineScope(err), "the caller must be able to tell this from a stream that ended")
}

func TestStopRunAddressesTheRun(t *testing.T) {
	var path, method string
	client := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		path, method = r.URL.Path, r.Method
		w.WriteHeader(http.StatusNoContent)
	})

	require.NoError(t, client.StopRun(t.Context(), "run-1"))

	assert.Equal(t, "/onex/agent/v1/runs/run-1/stop", path)
	assert.Equal(t, http.MethodPost, method)
}

// A run that cannot be named is refused here, before a request addresses the
// path of a run that does not exist.
func TestStopRunWithoutAnIdentifierDoesNotCallThePlatform(t *testing.T) {
	client := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("a request with no run id must not reach the platform")
	})

	err := client.StopRun(t.Context(), "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "runID")
}

// Terminal and Known answer two different questions, and the difference is what
// keeps a paused run from being read as a finished one.
func TestTerminalAndKnownAreDifferentQuestions(t *testing.T) {
	cases := []struct {
		event        onex.Event
		wantTerminal bool
		wantKnown    bool
	}{
		{onex.Event{Type: onex.EventDelta}, false, true},
		{onex.Event{Type: onex.EventStep}, false, true},
		{onex.Event{Type: onex.EventUsage}, false, true},
		{onex.Event{Type: onex.EventImage}, false, true},
		// An interrupt does not end the run: the pause is answered, and the
		// continuation arrives on the same stream. A client that treated the
		// stream closing as the end would report every paused run as finished.
		{onex.Event{Type: onex.EventInterrupt}, false, true},
		{onex.Event{Type: onex.EventFinal}, true, true},
		{onex.Event{Type: onex.EventError}, true, true},
		// Something added upstream later: not terminal, and not known — the
		// renderer says so rather than dropping it.
		{onex.Event{Type: "citation"}, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.event.Type, func(t *testing.T) {
			assert.Equal(t, tc.wantTerminal, tc.event.Terminal())
			assert.Equal(t, tc.wantKnown, tc.event.Known())
		})
	}
}

// An interrupt decodes into the fields a caller needs to decide what to do with
// it — the kind first, because a permission pause and a question take different
// answers.
func TestAnInterruptDecodesItsKind(t *testing.T) {
	client, _ := sseServer(t, []string{
		`data: {"type":"interrupt","runID":"run-1","interrupt":{"kind":"permission","requestID":"req-1","tool":"shell"}}` + "\n",
		`data: {"type":"interrupt","runID":"run-1","interrupt":{"kind":"question","requestID":"req-2","question":"哪门课？"}}` + "\n",
	})

	var got []onex.Interrupt
	err := client.SendMessage(t.Context(), "sess-abc", "hi", func(e onex.Event) error {
		if e.Interrupt != nil {
			got = append(got, *e.Interrupt)
		}
		return nil
	})
	require.NoError(t, err)

	require.Len(t, got, 2)
	assert.Equal(t, "permission", got[0].Kind)
	assert.Equal(t, "shell", got[0].Tool)
	assert.Equal(t, "req-1", got[0].RequestID)
	assert.Equal(t, "question", got[1].Kind)
	assert.Equal(t, "哪门课？", got[1].Question)
}

// An unknown event's fields still decode, so a renderer can show its type and
// whatever it recognises, and a JSON body with a shape this client does not model
// is not an error.
func TestAnEventWithUnmodelledFieldsStillDecodes(t *testing.T) {
	client, _ := sseServer(t, []string{
		`data: {"type":"citation","runID":"run-1","text":"来源","sources":[{"url":"x"}]}` + "\n",
	})

	var got onex.Event
	err := client.SendMessage(t.Context(), "sess-abc", "hi", func(e onex.Event) error {
		got = e
		return nil
	})
	require.NoError(t, err)

	assert.Equal(t, "citation", got.Type)
	assert.Equal(t, "来源", got.Text)
	assert.False(t, got.Known())
}

// The session identifier is a path segment, so it must be encoded rather than
// concatenated.
func TestTheSessionIdentifierIsEscaped(t *testing.T) {
	client, path := sseServer(t, []string{`data: {"type":"final"}` + "\n"})

	require.NoError(t, client.SendMessage(t.Context(), "sess/1", "hi", func(onex.Event) error { return nil }))

	assert.Equal(t, "/onex/agent/v1/sessions/sess/1/messages", *path,
		"the server's router, not this client, decides what a slash in an identifier means")
}
