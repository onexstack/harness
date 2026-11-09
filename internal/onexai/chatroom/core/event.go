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

package core

import (
	"encoding/json"
	"time"
)

// EventType names a fact in a room's append-only log.
type EventType string

const (
	EventMessageCreated EventType = "message.created"
	EventMessageEdited  EventType = "message.edited"
	EventMessageDeleted EventType = "message.deleted"
	EventReactionAdded  EventType = "reaction.added"
	EventReactionRemove EventType = "reaction.removed"
	EventMemberJoined   EventType = "member.joined"
	EventMemberLeft     EventType = "member.left"
	EventMemberUpdated  EventType = "member.updated"
	EventRoomUpdated    EventType = "room.updated"
	EventApprovalAsked  EventType = "approval.requested"
	EventApprovalDone   EventType = "approval.resolved"
)

// Event is one immutable fact. (RoomID, Seq) is its identity: every persistent
// change consumes a sequence number, so a client that has already seen message
// 10 still receives the edit that happened at 11.
//
// Payload carries the post-state, not an intent delta. Applying the same event
// twice therefore produces the same result, which is what lets the server's SQL
// and the client's reducer stay independent without drifting.
type Event struct {
	RoomID        string          `json:"room_id"`
	Seq           int64           `json:"seq"`
	Type          EventType       `json:"type"`
	ActorID       string          `json:"actor_id"`
	ClientEventID string          `json:"client_event_id,omitempty"`
	Payload       json.RawMessage `json:"payload"`
	CreatedAt     time.Time       `json:"created_at"`
}

// PayloadVersion is the schema version carried by every payload. A client that
// does not understand a version ignores the event rather than misapplying it.
const PayloadVersion = 1

// MessageCreatedPayload is the full post-state of a newly appended message.
type MessageCreatedPayload struct {
	V           int          `json:"v"`
	MessageID   string       `json:"message_id"`
	SenderID    string       `json:"sender_id"`
	SenderType  string       `json:"sender_type"`
	SenderName  string       `json:"sender_name"`
	ContentType string       `json:"content_type"`
	Content     string       `json:"content"`
	Attachments []Attachment `json:"attachments,omitempty"`
	Mentions    []string     `json:"mentions,omitempty"`
	ReplyTo     string       `json:"reply_to,omitempty"`
	AIRunID     string       `json:"ai_run_id,omitempty"`
}

// MessageEditedPayload carries the whole new revision.
type MessageEditedPayload struct {
	V           int          `json:"v"`
	MessageID   string       `json:"message_id"`
	Revision    int          `json:"revision"`
	Content     string       `json:"content"`
	Attachments []Attachment `json:"attachments,omitempty"`
	EditedAt    time.Time    `json:"edited_at"`
}

// MessageDeletedPayload is a tombstone. The read model clears the body.
type MessageDeletedPayload struct {
	V         int       `json:"v"`
	MessageID string    `json:"message_id"`
	Revision  int       `json:"revision"`
	DeletedAt time.Time `json:"deleted_at"`
	Reason    string    `json:"reason,omitempty"`
}

// ReactionPayload toggles one member's reaction on one message.
type ReactionPayload struct {
	V         int    `json:"v"`
	MessageID string `json:"message_id"`
	Emoji     string `json:"emoji"`
	On        bool   `json:"on"`
}

// MemberPayload carries a member's post-state.
type MemberPayload struct {
	V           int    `json:"v"`
	MemberID    string `json:"member_id"`
	MemberType  string `json:"member_type"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	NotifyLevel string `json:"notify_level,omitempty"`
	Banned      bool   `json:"banned,omitempty"`
}

// RoomUpdatedPayload carries only the fields that changed.
type RoomUpdatedPayload struct {
	V          int             `json:"v"`
	Name       *string         `json:"name,omitempty"`
	Topic      *string         `json:"topic,omitempty"`
	JoinPolicy *string         `json:"join_policy,omitempty"`
	AIPolicy   json.RawMessage `json:"ai_policy,omitempty"`
}

// ApprovalPayload is a human-in-the-loop decision point.
type ApprovalPayload struct {
	V           int             `json:"v"`
	RunID       string          `json:"run_id"`
	InterruptID string          `json:"interrupt_id"`
	Tool        string          `json:"tool,omitempty"`
	Args        json.RawMessage `json:"args,omitempty"`
	Decision    string          `json:"decision,omitempty"`
	ExpiresAt   *time.Time      `json:"expires_at,omitempty"`
}

// AppendCommand is what the application asks the log to record.
type AppendCommand struct {
	RoomID        string
	ActorID       string
	ClientEventID string
	Type          EventType
	Payload       any
}

// Approval is the reducer's view of a pending or resolved approval.
type Approval struct {
	RunID       string          `json:"run_id"`
	InterruptID string          `json:"interrupt_id"`
	Tool        string          `json:"tool,omitempty"`
	Args        json.RawMessage `json:"args,omitempty"`
	Decision    string          `json:"decision,omitempty"`
	RequestedAt time.Time       `json:"requested_at"`
	ExpiresAt   *time.Time      `json:"expires_at,omitempty"`
}
