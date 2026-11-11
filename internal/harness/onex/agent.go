// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package onex

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
)

// The conversation surface, as the agent service registers it.
//
// Two of the three are hand-written gin routes rather than contract operations:
// onexmesh refuses to emit a route for a streaming RPC, and ox-idlgen requires
// the OpenAPI document and the .proto to correspond one for one, so a stream
// cannot appear in either. Their shape therefore lives in
// onex-rfcs/mapping/09-agent.md and in this repository's copy of it — and a
// change there is a change this client has to follow by hand. That is the cost
// of the surface, not of the client; it is recorded here so the next person
// editing either side knows where the other half is.
const (
	// SessionPath creates a conversation. It is a contract operation, so its body
	// and response are generated from agent.proto.
	SessionPath = "/v1/sessions"

	// MessagePathTemplate sends one message and answers with an event stream. One
	// of the two hand-written routes.
	MessagePathTemplate = "/v1/sessions/%s/messages"

	// StopRunPathTemplate cancels a run. The other hand-written route.
	StopRunPathTemplate = "/v1/runs/%s/stop"
)

// Event type names, mirroring internal/agent/pkg/stream in the onex repository.
//
// They are spelled out rather than inferred: this is another service's wire
// vocabulary, and a value this client does not recognise is one it must render
// generically rather than mislabel. An unknown type is surfaced as-is — see
// Event.KnownType.
const (
	EventDelta     = "delta"
	EventStep      = "step"
	EventUsage     = "usage"
	EventInterrupt = "interrupt"
	EventFinal     = "final"
	EventError     = "error"
	EventImage     = "image"
)

// Event is one event of a run.
//
// # Why the tags are spelled the way they are
//
// They are the server's, field for field, because a wrong one decodes to a zero
// and shows up as an answer with no text rather than as a failure. The union
// means most fields are absent on any given event, which is why every optional
// one is a pointer or carries omitempty on the server side.
type Event struct {
	Type string `json:"type"`
	// RunID is what StopRun takes. It is on every event the server can attribute
	// to a run, so a client that missed the first one still learns it.
	RunID string `json:"runID"`
	// Text is an incremental fragment for delta, and the whole answer for final.
	Text string `json:"text"`
	// Reasoning marks a delta as the model's reasoning rather than its answer.
	Reasoning bool `json:"reasoning"`
	// Steps is the tool log for a step event.
	Steps []Step `json:"steps"`
	// Usage is the accumulated token usage.
	Usage *Usage `json:"usage"`
	// Interrupt describes a pause awaiting a decision.
	Interrupt *Interrupt `json:"interrupt"`
	// Error is the cause of an error event.
	Error string `json:"error"`
	// Stopped marks a final that ended because the run was cancelled.
	Stopped bool `json:"stopped"`
	// Images are references for an image event, never bytes.
	Images []ImageRef `json:"images"`
}

// Step is one tool invocation.
type Step struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMs int64  `json:"durationMs"`
	Tokens     int64  `json:"tokens"`
	ID         string `json:"id"`
	Result     string `json:"result"`
}

// Usage is a run's accumulated token usage.
type Usage struct {
	PromptTokens     int64 `json:"promptTokens"`
	CompletionTokens int64 `json:"completionTokens"`
	TotalTokens      int64 `json:"totalTokens"`
	ReasoningTokens  int64 `json:"reasoningTokens"`
	Calls            int64 `json:"calls"`
}

// Interrupt describes a run paused for a human's decision.
type Interrupt struct {
	// Kind is "permission" (a tool call was held) or "question" (the model asked).
	//
	// The two need different answers, which is why a client must read it before
	// offering to continue: a permission wants allow/deny, a question wants text.
	Kind string `json:"kind"`
	// RequestID names this pause. An answer that names a stale one is refused.
	RequestID string `json:"requestID"`
	// Tool is the held tool, for a permission pause.
	Tool string `json:"tool"`
	// Question is the model's text, for a question pause.
	Question string `json:"question"`
}

// ImageRef names an image without carrying its bytes.
type ImageRef struct {
	AssetID   string `json:"asset_id"`
	ObjectKey string `json:"object_key"`
	URL       string `json:"url"`
	MimeType  string `json:"mime_type"`
	Name      string `json:"name"`
	Source    string `json:"source"`
}

// Terminal reports whether this event ends the run.
//
// A stream ends with either a final or an error. An interrupt does *not* end it —
// the run is paused and the pause is answered — which is why a client cannot
// decide it is finished by the stream closing.
func (e Event) Terminal() bool { return e.Type == EventFinal || e.Type == EventError }

// Known reports whether this client recognises the event's type.
//
// It exists so that an event added upstream is rendered as "something happened"
// rather than as the empty middle of a run: a client that switched on Type and
// had no default would silently drop it, and a conversation with a gap in it
// looks like a model that said nothing.
func (e Event) Known() bool {
	switch e.Type {
	case EventDelta, EventStep, EventUsage, EventInterrupt, EventFinal, EventError, EventImage:
		return true
	default:
		return false
	}
}

// CreateSession opens a conversation and returns its identifier.
//
// The session is owned by the caller's account — the platform takes that from
// the token, not from the request — so a machine credential's session belongs to
// the key's owner, which is what makes its usage land on their ledger.
func (c *Client) CreateSession(ctx context.Context) (string, error) {
	// An empty body rather than a null one: the contract's request message has no
	// required field, and a server that reads a body expects an object.
	var resp struct {
		SessionID string `json:"sessionID"`
	}
	if err := c.post(ctx, auth.ServiceAgent, SessionPath, map[string]any{}, &resp); err != nil {
		return "", err
	}
	if resp.SessionID == "" {
		return "", fmt.Errorf("创建会话成功但响应里没有 sessionID")
	}
	return resp.SessionID, nil
}

// SendMessage sends one message and calls onEvent for each event of the run.
//
// # What the caller is handed
//
// The platform's events, in order, until the stream ends or onEvent returns an
// error. Rendering is the caller's: this function has no opinion about what a
// delta looks like on a terminal, and the alternative — returning a rendered
// string — would make the client's output someone else's decision.
//
// # Why the context is the only bound
//
// A run may take minutes, so there is no timeout on the exchange (see
// auth.NewStreamClient). Cancelling ctx is how a caller stops waiting; the run
// itself continues upstream unless StopRun is called, which is a distinction the
// caller has to make deliberately — Ctrl-C ends the *rendering*, not the work.
func (c *Client) SendMessage(ctx context.Context, sessionID, content string, onEvent func(Event) error) error {
	body, err := json.Marshal(map[string]any{"content": content})
	if err != nil {
		return fmt.Errorf("编码消息失败: %w", err)
	}

	resp, err := c.send(ctx, c.stream, http.MethodPost, auth.ServiceAgent,
		fmt.Sprintf(MessagePathTemplate, sessionID), body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return readEventStream(resp.Body, onEvent)
}

// StopRun cancels a run.
//
// # Why a client that only reads needs this
//
// Disconnecting does not stop anything: the run holds the upstream, spends the
// owner's allowance, and writes its answer to a session nobody is watching. A
// caller that has decided it no longer wants the result has to say so, and this
// is the only way to say it.
func (c *Client) StopRun(ctx context.Context, runID string) error {
	if runID == "" {
		return fmt.Errorf("停止运行需要 runID")
	}
	return c.post(ctx, auth.ServiceAgent, fmt.Sprintf(StopRunPathTemplate, runID), map[string]any{}, nil)
}

// maxEventBytes bounds one SSE line.
//
// A step's result is truncated upstream, and an event is small by construction —
// images travel as references. The bound is here because bufio.Scanner has a
// default of 64 KiB and *stops* at it: a line over that ends the scan with an
// error, which is a stream that dies for a reason no one can see.
const maxEventBytes = 1 << 20

// readEventStream decodes the SSE body.
//
// # What is deliberately not handled
//
// The server writes one event per `data:` line, which is the shape recorded in
// onex-rfcs/mapping/09-agent.md. Multi-line data, `event:` fields and `id:`
// fields are not produced, and a parser that tolerated them would be code
// nothing tests and nothing needs. What *is* handled is everything the transport
// itself can add: comment lines (`:heartbeat`), blank separators, and the
// `data:` prefix with or without its space.
func readEventStream(body io.Reader, onEvent func(Event) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64<<10), maxEventBytes)

	for scanner.Scan() {
		payload, ok := ssePayload(scanner.Text())
		if !ok {
			continue
		}

		var event Event
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			// Reported rather than skipped. A data line that is not JSON means the
			// server's shape changed, and a client that dropped it would show a
			// conversation with a silent hole in it.
			return fmt.Errorf("解析流事件失败: %w（原始内容：%s）", err, truncate(payload, 200))
		}
		if err := onEvent(event); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// ssePayload extracts the value of a `data:` line, and reports whether the line
// was one.
func ssePayload(line string) (string, bool) {
	value, ok := strings.CutPrefix(line, "data:")
	if !ok {
		// A comment, a blank separator, or a field this server does not write.
		return "", false
	}
	return strings.TrimSpace(value), true
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
