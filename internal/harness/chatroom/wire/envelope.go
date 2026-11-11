// Copyright 2026 Lingfei Kong <colin404@foxmail.com>
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package wire defines the chatroom WebSocket envelope. It is deliberately
// transport-thin: the server and the TUI share these types, so a field rename
// cannot silently desynchronise the two ends.
package wire

import (
	"encoding/json"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// ProtocolVersion is the version carried in every frame.
const ProtocolVersion = 2

// Client command types.
const (
	TypeHello       = "hello"
	TypeJoin        = "room.join"
	TypeLeave       = "room.leave"
	TypeSyncRequest = "room.sync"
	TypeSend        = "message.send"
	TypeEdit        = "message.edit"
	TypeDelete      = "message.delete"
	TypeReaction    = "reaction.set"
	TypeRead        = "read.set"
	TypeTyping      = "typing.set"
	TypeApprove     = "ai.approve"
	TypePing        = "ping"
)

// Server frame types. There are only two payload-carrying carriers: Event for
// everything durable and Signal for everything ephemeral.
const (
	TypeReady     = "ready"
	TypeEvent     = "event"
	TypeSignal    = "signal"
	TypeSyncBatch = "sync.batch"
	TypeSnapshot  = "room.snapshot"
	TypeAck       = "ack"
	TypeError     = "error"
	TypePong      = "pong"
)

// ClientFrame is one frame from a client.
type ClientFrame struct {
	V       int             `json:"v,omitempty"`
	ID      string          `json:"id,omitempty"`
	Type    string          `json:"type"`
	RoomID  string          `json:"room_id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// ServerFrame is one frame to a client.
type ServerFrame struct {
	V      int    `json:"v"`
	Type   string `json:"type"`
	ID     string `json:"id,omitempty"`
	RoomID string `json:"room_id,omitempty"`
	// Payload is a struct or a json.RawMessage. The hub marshals a broadcast
	// once and shares the bytes between connections.
	Payload any `json:"payload,omitempty"`
}

// HelloPayload subscribes the connection to a set of rooms in one round trip.
type HelloPayload struct {
	Client       string       `json:"client,omitempty"`
	Protocol     int          `json:"protocol,omitempty"`
	Rooms        []RoomCursor `json:"rooms,omitempty"`
	Capabilities []string     `json:"capabilities,omitempty"`
}

// RoomCursor is the client's last applied sequence for a room.
type RoomCursor struct {
	RoomID   string `json:"room_id"`
	AfterSeq int64  `json:"after_seq,omitempty"`
}

// ReadyPayload is the handshake response. It is sent before any room snapshot.
type ReadyPayload struct {
	Protocol     int         `json:"protocol"`
	HeartbeatSec int         `json:"heartbeat_sec"`
	Rooms        []RoomState `json:"rooms,omitempty"`
	Limits       Limits      `json:"limits"`
}

// RoomState reports whether a requested room was joined.
type RoomState struct {
	RoomID  string `json:"room_id"`
	LastSeq int64  `json:"last_seq"`
	Joined  bool   `json:"joined"`
	Error   string `json:"error,omitempty"`
}

// Limits advertises the server's frame and input bounds.
type Limits struct {
	MaxFrameBytes int64 `json:"max_frame_bytes"`
	MaxTextBytes  int   `json:"max_text_bytes"`
	TypingTTLSec  int   `json:"typing_ttl_sec"`
}

// JoinPayload requests one room and, when the client has history, its cursor.
type JoinPayload struct {
	RoomID   string `json:"room_id"`
	AfterSeq int64  `json:"after_seq,omitempty"`
	Tail     int    `json:"tail,omitempty"`
}

// LeavePayload removes one room from the connection.
type LeavePayload struct {
	RoomID string `json:"room_id"`
}

// SyncPayload asks for durable events after a cursor.
type SyncPayload struct {
	RoomID   string `json:"room_id"`
	AfterSeq int64  `json:"after_seq"`
	Limit    int    `json:"limit,omitempty"`
}

// SendPayload creates a message. ClientEventID is the idempotency key.
type SendPayload struct {
	ClientEventID string            `json:"client_event_id"`
	ContentType   string            `json:"content_type,omitempty"`
	Content       string            `json:"content"`
	Attachments   []core.Attachment `json:"attachments,omitempty"`
	Mentions      []string          `json:"mentions,omitempty"`
	ReplyTo       string            `json:"reply_to,omitempty"`
}

// EditPayload replaces a message's content at a revision.
type EditPayload struct {
	MessageID   string            `json:"message_id"`
	Revision    int               `json:"revision"`
	Content     string            `json:"content"`
	Attachments []core.Attachment `json:"attachments,omitempty"`
}

// DeletePayload retracts a message at a revision.
type DeletePayload struct {
	MessageID string `json:"message_id"`
	Revision  int    `json:"revision"`
}

// ReactionSetPayload toggles one reaction.
type ReactionSetPayload struct {
	MessageID string `json:"message_id"`
	Emoji     string `json:"emoji"`
	On        bool   `json:"on"`
}

// ReadPayload advances the caller's read cursor.
type ReadPayload struct {
	Seq int64 `json:"seq"`
}

// TypingPayload reports whether the caller is typing.
type TypingPayload struct {
	On bool `json:"on"`
}

// ApprovePayload answers a human-in-the-loop request.
type ApprovePayload struct {
	RunID       string `json:"run_id"`
	InterruptID string `json:"interrupt_id"`
	Decision    string `json:"decision"`
	Answer      string `json:"answer,omitempty"`
}

// SnapshotPayload is a bounded view of a room's read model. Reason is "join"
// for the initial view and "history" for an upward page.
type SnapshotPayload struct {
	Reason        string         `json:"reason"`
	Room          core.Room      `json:"room"`
	Viewer        core.Member    `json:"viewer"`
	Members       []core.Member  `json:"members,omitempty"`
	Messages      []core.Message `json:"messages"`
	HighWatermark int64          `json:"high_watermark"`
	FromSeq       int64          `json:"from_seq"`
}

// SyncBatchPayload is a page of durable events plus the cursor to continue
// from. NextSeq is authoritative: a gap in seq is a hole, not a reason to wait.
type SyncBatchPayload struct {
	Events        []core.Event `json:"events"`
	NextSeq       int64        `json:"next_seq"`
	HighWatermark int64        `json:"high_watermark"`
	HasMore       bool         `json:"has_more"`
}

// AckPayload confirms a client command. The durable event with the same seq
// follows through the room broadcast; the client deduplicates by (room, seq).
type AckPayload struct {
	Seq int64 `json:"seq"`
}

// ErrorPayload is a structured failure.
type ErrorPayload struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable,omitempty"`
}

// PongPayload carries the server's watermark for each joined room. A client
// whose cursor is behind syncs immediately; this is what catches a dropped
// final frame when no later message follows.
type PongPayload struct {
	Watermarks map[string]int64 `json:"watermarks"`
}

// Signal kinds. Signals are ephemeral: no seq, no replay, safe to drop.
const (
	SignalPresenceSnapshot = "presence.snapshot"
	SignalPresenceDelta    = "presence.delta"
	SignalTyping           = "typing"
	SignalRead             = "read"
	SignalAIStream         = "ai.stream"
	SignalAIStatus         = "ai.status"
	SignalMembership       = "membership.changed"
)

// Signal is an ephemeral state change.
type Signal struct {
	Kind    string `json:"kind"`
	RoomID  string `json:"room_id"`
	Payload any    `json:"payload,omitempty"`
}

// PresenceSnapshot lists the members currently online in a room.
type PresenceSnapshot struct {
	Members []string `json:"members"`
}

// PresenceDelta reports one member's transition.
type PresenceDelta struct {
	MemberID string `json:"member_id"`
	Status   string `json:"status"` // online|offline
}

// TypingSignal reports that a member is typing until ExpiresAt (unix millis).
type TypingSignal struct {
	MemberID    string `json:"member_id"`
	DisplayName string `json:"display_name,omitempty"`
	ExpiresAt   int64  `json:"expires_at"`
}

// ReadSignal reports a member's read watermark.
type ReadSignal struct {
	MemberID string `json:"member_id"`
	Seq      int64  `json:"seq"`
}

// AIStreamSignal is one chunk of a streaming agent answer.
type AIStreamSignal struct {
	RunID     string `json:"run_id"`
	StreamID  string `json:"stream_id"`
	AgentName string `json:"agent_name"`
	Kind      string `json:"kind"` // answer|reasoning|progress
	Delta     string `json:"delta,omitempty"`
}

// AIStatusSignal reports a run's state.
type AIStatusSignal struct {
	RunID         string `json:"run_id"`
	State         string `json:"state"`
	QueuePosition int    `json:"queue_position,omitempty"`
	Error         string `json:"error,omitempty"`
}
