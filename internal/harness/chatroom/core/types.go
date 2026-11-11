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

	"github.com/onexstack/onexai/pkg/media"
)

// Room visibility and join policy values.
const (
	VisibilityPrivate = "private"
	VisibilityPublic  = "public"

	JoinPolicyInvite = "invite"
	JoinPolicyOpen   = "open"
)

// Member types, roles and notification levels.
const (
	MemberHuman = "human"
	MemberAgent = "agent"

	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"

	NotifyAll     = "all"
	NotifyMention = "mention"
	NotifyNone    = "none"
)

// Attachment is a reference to a piece of media the client has already
// uploaded. Attachments never carry bytes: a message frame is read by every
// connected client, and a screenshot must not be copied through that path.
type Attachment = media.Ref

// Room is the room's metadata.
type Room struct {
	RoomID       string          `json:"room_id"`
	Name         string          `json:"name"`
	Topic        string          `json:"topic,omitempty"`
	Visibility   string          `json:"visibility"`
	JoinPolicy   string          `json:"join_policy"`
	OwnerID      string          `json:"owner_id"`
	AIPolicy     json.RawMessage `json:"ai_policy,omitempty"`
	ClientRoomID string          `json:"-"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	ArchivedAt   *time.Time      `json:"archived_at,omitempty"`
}

// Member is a human or agent in a room.
type Member struct {
	RoomID         string     `json:"room_id"`
	MemberID       string     `json:"member_id"`
	MemberType     string     `json:"member_type"`
	DisplayName    string     `json:"display_name"`
	Role           string     `json:"role"`
	NotifyLevel    string     `json:"notify_level"`
	LastReadSeq    int64      `json:"last_read_seq"`
	LastMentionSeq int64      `json:"last_mention_seq"`
	JoinedAt       time.Time  `json:"joined_at"`
	LeftAt         *time.Time `json:"left_at,omitempty"`
	BannedAt       *time.Time `json:"banned_at,omitempty"`
}

// Active reports whether the member is still in the room.
func (m *Member) Active() bool {
	return m != nil && m.LeftAt == nil && m.BannedAt == nil
}

// Message is the read model of a message at its current revision.
type Message struct {
	RoomID      string       `json:"room_id"`
	Seq         int64        `json:"seq"`
	MessageID   string       `json:"message_id"`
	SenderID    string       `json:"sender_id"`
	SenderType  string       `json:"sender_type"`
	SenderName  string       `json:"sender_name"`
	ContentType string       `json:"content_type"`
	Content     string       `json:"content"`
	Attachments []Attachment `json:"attachments,omitempty"`
	Mentions    []string     `json:"mentions,omitempty"`
	ReplyTo     string       `json:"reply_to,omitempty"`
	Revision    int          `json:"revision"`
	AIRunID     string       `json:"ai_run_id,omitempty"`
	EditedAt    *time.Time   `json:"edited_at,omitempty"`
	DeletedAt   *time.Time   `json:"deleted_at,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
}

// Deleted reports whether the message has been retracted. The row remains as a
// tombstone so a client that reconnects learns about the retraction.
func (m *Message) Deleted() bool { return m != nil && m.DeletedAt != nil }

// RoomSummary is a room as it appears in the caller's room list.
type RoomSummary struct {
	Room           Room       `json:"room"`
	LastSeq        int64      `json:"last_seq"`
	LastMessageSeq int64      `json:"last_message_seq"`
	LastMessageAt  *time.Time `json:"last_message_at,omitempty"`
	LastPreview    string     `json:"last_preview,omitempty"`
	Unread         int64      `json:"unread"`
	MentionUnread  bool       `json:"mention_unread"`
	// Online is filled by the transport from its local connection table; it is
	// not part of the persisted summary.
	Online int `json:"online"`
}
