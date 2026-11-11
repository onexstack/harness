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

// Package store defines the chatroom persistence ports.
//
// Every table has a standard onexstack store: Create/Update/Delete/Get/List over
// where.Options, plus an XxxExpansion for the operations that are specific to
// the chatroom. The aggregate IStore keeps the original domain methods so
// app.Service does not change shape; those methods delegate to the per-table
// stores.
package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/onexstack/onexstack/pkg/store/where"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// RoomStore persists chatroom.room rows.
type RoomStore interface {
	Create(ctx context.Context, obj *core.Room) error
	Update(ctx context.Context, obj *core.Room) error
	Delete(ctx context.Context, opts *where.Options) error
	Get(ctx context.Context, opts *where.Options) (*core.Room, error)
	List(ctx context.Context, opts *where.Options) (int64, []*core.Room, error)

	RoomExpansion
}

// RoomExpansion holds room operations that are not the standard five.
type RoomExpansion interface {
	// CreateWithMembers creates a room, its sequence row and its initial
	// members in one transaction.
	CreateWithMembers(ctx context.Context, room core.Room, members []core.Member) error
	// GetByClientID returns the room a retried create refers to.
	GetByClientID(ctx context.Context, ownerID, clientRoomID string) (*core.Room, error)
	// ListForMember returns the caller's rooms with unread counts.
	ListForMember(ctx context.Context, memberID string) ([]core.RoomSummary, error)
}

// RoomSeqStore persists chatroom.room_seq rows.
type RoomSeqStore interface {
	Create(ctx context.Context, obj *RoomSeq) error
	Update(ctx context.Context, obj *RoomSeq) error
	Delete(ctx context.Context, opts *where.Options) error
	Get(ctx context.Context, opts *where.Options) (*RoomSeq, error)
	List(ctx context.Context, opts *where.Options) (int64, []*RoomSeq, error)

	RoomSeqExpansion
}

// RoomSeqExpansion holds sequence operations that are not the standard five.
type RoomSeqExpansion interface {
	// LastSeq returns the committed high watermark for a room.
	LastSeq(ctx context.Context, roomID string) (int64, error)
}

// MemberStore persists chatroom.room_member rows.
type MemberStore interface {
	Create(ctx context.Context, obj *core.Member) error
	Update(ctx context.Context, obj *core.Member) error
	Delete(ctx context.Context, opts *where.Options) error
	Get(ctx context.Context, opts *where.Options) (*core.Member, error)
	List(ctx context.Context, opts *where.Options) (int64, []*core.Member, error)

	MemberExpansion
}

// MemberExpansion holds member operations that are not the standard five.
type MemberExpansion interface {
	// ListActive returns the roster: members who have neither left nor been
	// banned, oldest join first.
	ListActive(ctx context.Context, roomID string) ([]core.Member, error)
	// AdvanceRead moves the read watermark forward.
	AdvanceRead(ctx context.Context, roomID, memberID string, seq int64) error
}

// EventStore persists chatroom.room_event rows.
type EventStore interface {
	Create(ctx context.Context, obj *core.Event) error
	Update(ctx context.Context, obj *core.Event) error
	Delete(ctx context.Context, opts *where.Options) error
	Get(ctx context.Context, opts *where.Options) (*core.Event, error)
	List(ctx context.Context, opts *where.Options) (int64, []*core.Event, error)

	EventExpansion
}

// EventExpansion holds event-log operations that are not the standard five.
type EventExpansion interface {
	// Append records one command and applies its read-model effects in a
	// transaction, allocating the next sequence number.
	Append(ctx context.Context, cmd core.AppendCommand) (*core.Event, error)
	// ListAfter returns events with seq > afterSeq, bounded by the
	// high-watermark.
	ListAfter(ctx context.Context, roomID string, afterSeq, highWatermark int64, limit int) ([]core.Event, error)
}

// MessageStore persists chatroom.room_message rows.
type MessageStore interface {
	Create(ctx context.Context, obj *core.Message) error
	Update(ctx context.Context, obj *core.Message) error
	Delete(ctx context.Context, opts *where.Options) error
	Get(ctx context.Context, opts *where.Options) (*core.Message, error)
	List(ctx context.Context, opts *where.Options) (int64, []*core.Message, error)

	MessageExpansion
}

// MessageExpansion holds message operations that are not the standard five.
type MessageExpansion interface {
	// ListBefore returns messages with seq < beforeSeq, newest page first in
	// the query but oldest-first in the result.
	ListBefore(ctx context.Context, roomID string, beforeSeq, highWatermark int64, limit int) ([]core.Message, error)
	// Search returns messages whose content matches query.
	Search(ctx context.Context, roomID, query string, limit int) ([]core.Message, error)
	// GetByID returns one message by its business id within a room.
	GetByID(ctx context.Context, roomID, messageID string) (*core.Message, error)
}

// ReactionStore persists chatroom.room_reaction rows.
type ReactionStore interface {
	Create(ctx context.Context, obj *Reaction) error
	Update(ctx context.Context, obj *Reaction) error
	Delete(ctx context.Context, opts *where.Options) error
	Get(ctx context.Context, opts *where.Options) (*Reaction, error)
	List(ctx context.Context, opts *where.Options) (int64, []*Reaction, error)

	ReactionExpansion
}

// ReactionExpansion holds reaction operations that are not the standard five.
type ReactionExpansion interface{}

// AIRunStore persists chatroom.room_ai_run rows.
type AIRunStore interface {
	Create(ctx context.Context, obj *AIRun) error
	Update(ctx context.Context, obj *AIRun) error
	Delete(ctx context.Context, opts *where.Options) error
	Get(ctx context.Context, opts *where.Options) (*AIRun, error)
	List(ctx context.Context, opts *where.Options) (int64, []*AIRun, error)

	AIRunExpansion
}

// AIRunExpansion holds run operations that are not the standard five.
type AIRunExpansion interface{}

// RoomSeq is one room's sequence counters.
type RoomSeq struct {
	RoomID         string
	LastSeq        int64
	LastMessageSeq int64
	LastMessageAt  *time.Time
	LastPreview    string
}

// Reaction is one member's emoji reaction on one message.
type Reaction struct {
	RoomID    string
	MessageID string
	MemberID  string
	Emoji     string
	CreatedAt time.Time
}

// AIRun is one agent run recorded against a room.
type AIRun struct {
	RunID            string
	RoomID           string
	TriggerSeq       int64
	TriggerMessageID string
	AgentName        string
	StreamID         string
	Status           string
	OwnerInstance    string
	Pending          json.RawMessage
	Error            string
	StartedAt        *time.Time
	EndedAt          *time.Time
}

// IStore is the chatroom's persistence port. The aggregate domain methods are
// kept so app.Service reads as before; each delegates to the per-table store.
type IStore interface {
	Migrate(ctx context.Context) error
	Append(ctx context.Context, cmd core.AppendCommand) (*core.Event, error)

	Rooms() RoomStore
	RoomSeqs() RoomSeqStore
	Members() MemberStore
	Events() EventStore
	Messages() MessageStore
	Reactions() ReactionStore
	AIRuns() AIRunStore

	// The original domain surface, kept for app.Service compatibility.
	CreateRoom(ctx context.Context, room core.Room, members []core.Member) error
	GetRoom(ctx context.Context, roomID string) (*core.Room, error)
	GetRoomByClientID(ctx context.Context, ownerID, clientRoomID string) (*core.Room, error)
	ListRooms(ctx context.Context, memberID string) ([]core.RoomSummary, error)
	GetMember(ctx context.Context, roomID, memberID string) (*core.Member, error)
	ListMembers(ctx context.Context, roomID string) ([]core.Member, error)
	AdvanceRead(ctx context.Context, roomID, memberID string, seq int64) error
	LastSeq(ctx context.Context, roomID string) (int64, error)
	ListEventsAfter(ctx context.Context, roomID string, afterSeq, highWatermark int64, limit int) ([]core.Event, error)
	ListMessagesBefore(ctx context.Context, roomID string, beforeSeq, highWatermark int64, limit int) ([]core.Message, error)
	GetMessage(ctx context.Context, roomID, messageID string) (*core.Message, error)
	SearchMessages(ctx context.Context, roomID, query string, limit int) ([]core.Message, error)
}
