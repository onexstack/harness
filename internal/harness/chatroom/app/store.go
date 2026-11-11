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

package app

import (
	"encoding/json"

	chatstore "code.feizaonet.com/ai/harness/internal/harness/chatroom/store"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// Store is the persistence port. The PostgreSQL implementation is the production
// one; the in-memory implementation exists so the application and gateway can be
// tested without a database.
//
// It is the store package's aggregate: the per-table standard stores plus the
// domain operations that span tables. The alias keeps every app.Service call
// site reading as before while the table access lives behind Rooms()/Members()/
// Events()/Messages().
type Store = chatstore.IStore

// Actor is the authenticated caller of a command.
type Actor struct {
	ID      string
	Name    string
	Kind    string // human|agent
	IsAdmin bool   // platform administrator
}

// CreateRoomRequest is the input of Service.CreateRoom.
type CreateRoomRequest struct {
	Name         string
	Topic        string
	Visibility   string
	JoinPolicy   string
	ClientRoomID string
	AgentIDs     []string
	AIPolicy     json.RawMessage
}

// JoinResult is the bounded view returned when a connection joins a room.
type JoinResult struct {
	Room          core.Room
	Viewer        core.Member
	Members       []core.Member
	Messages      []core.Message
	Events        []core.Event
	HighWatermark int64
	NextSeq       int64
	HasMore       bool
	Snapshot      bool
}

// SyncResult is a page of durable events.
type SyncResult struct {
	Events        []core.Event
	NextSeq       int64
	HighWatermark int64
	HasMore       bool
}

// SendRequest is the input of Service.Send.
type SendRequest struct {
	RoomID        string
	ClientEventID string
	ContentType   string
	Content       string
	Attachments   []core.Attachment
	Mentions      []string
	ReplyTo       string
}

// EditRequest is the input of Service.Edit.
type EditRequest struct {
	RoomID      string
	MessageID   string
	Revision    int
	Content     string
	Attachments []core.Attachment
}
