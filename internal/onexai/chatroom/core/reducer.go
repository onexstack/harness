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
	"fmt"
	"sort"
	"time"
)

// RoomState is the materialised view produced by applying a room's events in
// sequence order. The TUI keeps one of these per room; tests use it to prove
// that live application and replay converge.
type RoomState struct {
	Room      Room
	Members   map[string]*Member
	Messages  map[int64]*Message
	Reactions map[string]map[string]map[string]struct{} // messageID -> emoji -> memberID
	Approvals map[string]Approval                       // runID -> approval
	Cursor    int64
}

// NewRoomState returns an empty state for a room.
func NewRoomState(room Room) *RoomState {
	return &RoomState{
		Room:      room,
		Members:   make(map[string]*Member),
		Messages:  make(map[int64]*Message),
		Reactions: make(map[string]map[string]map[string]struct{}),
		Approvals: make(map[string]Approval),
	}
}

// Apply folds one event into the state. Events at or below the cursor are
// ignored, which makes replay idempotent. Unknown event types advance the
// cursor and are otherwise ignored, so an older client keeps working against a
// newer server.
func (s *RoomState) Apply(e Event) error {
	if e.Seq <= 0 {
		return fmt.Errorf("chatroom: event has non-positive seq %d", e.Seq)
	}
	if e.Seq <= s.Cursor {
		return nil
	}

	switch e.Type {
	case EventMessageCreated:
		var p MessageCreatedPayload
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("chatroom: decode %s: %w", e.Type, err)
		}
		s.Messages[e.Seq] = &Message{
			RoomID:      e.RoomID,
			Seq:         e.Seq,
			MessageID:   p.MessageID,
			SenderID:    p.SenderID,
			SenderType:  p.SenderType,
			SenderName:  p.SenderName,
			ContentType: p.ContentType,
			Content:     p.Content,
			Attachments: p.Attachments,
			Mentions:    p.Mentions,
			ReplyTo:     p.ReplyTo,
			Revision:    1,
			AIRunID:     p.AIRunID,
			CreatedAt:   e.CreatedAt,
		}
	case EventMessageEdited:
		var p MessageEditedPayload
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("chatroom: decode %s: %w", e.Type, err)
		}
		if m := s.messageByID(p.MessageID); m != nil {
			m.Content = p.Content
			m.Attachments = p.Attachments
			m.Revision = p.Revision
			m.EditedAt = timePtr(p.EditedAt)
		}
	case EventMessageDeleted:
		var p MessageDeletedPayload
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("chatroom: decode %s: %w", e.Type, err)
		}
		if m := s.messageByID(p.MessageID); m != nil {
			m.Content = ""
			m.Attachments = nil
			m.Revision = p.Revision
			m.DeletedAt = timePtr(p.DeletedAt)
		}
	case EventReactionAdded, EventReactionRemove:
		var p ReactionPayload
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("chatroom: decode %s: %w", e.Type, err)
		}
		if p.On {
			s.addReaction(p.MessageID, p.Emoji, e.ActorID)
		} else {
			s.removeReaction(p.MessageID, p.Emoji, e.ActorID)
		}
	case EventMemberJoined, EventMemberLeft, EventMemberUpdated:
		var p MemberPayload
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("chatroom: decode %s: %w", e.Type, err)
		}
		s.applyMember(e, p)
	case EventRoomUpdated:
		var p RoomUpdatedPayload
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("chatroom: decode %s: %w", e.Type, err)
		}
		if p.Name != nil {
			s.Room.Name = *p.Name
		}
		if p.Topic != nil {
			s.Room.Topic = *p.Topic
		}
		if p.JoinPolicy != nil {
			s.Room.JoinPolicy = *p.JoinPolicy
		}
		if len(p.AIPolicy) > 0 {
			s.Room.AIPolicy = p.AIPolicy
		}
		s.Room.UpdatedAt = e.CreatedAt
	case EventApprovalAsked, EventApprovalDone:
		var p ApprovalPayload
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("chatroom: decode %s: %w", e.Type, err)
		}
		a := s.Approvals[p.RunID]
		a.RunID = p.RunID
		a.InterruptID = p.InterruptID
		a.Tool = p.Tool
		a.Args = p.Args
		a.RequestedAt = e.CreatedAt
		a.ExpiresAt = p.ExpiresAt
		if e.Type == EventApprovalDone {
			a.Decision = p.Decision
		}
		s.Approvals[p.RunID] = a
	default:
		// Forward compatibility: an unknown event is a fact this client does
		// not render, not a reason to stop advancing.
	}

	s.Cursor = e.Seq
	return nil
}

func (s *RoomState) applyMember(e Event, p MemberPayload) {
	m := s.Members[p.MemberID]
	if m == nil {
		m = &Member{
			RoomID:      e.RoomID,
			MemberID:    p.MemberID,
			MemberType:  p.MemberType,
			DisplayName: p.DisplayName,
			Role:        p.Role,
			NotifyLevel: p.NotifyLevel,
			JoinedAt:    e.CreatedAt,
		}
		s.Members[p.MemberID] = m
	}
	if p.MemberType != "" {
		m.MemberType = p.MemberType
	}
	if p.DisplayName != "" {
		m.DisplayName = p.DisplayName
	}
	if p.Role != "" {
		m.Role = p.Role
	}
	if p.NotifyLevel != "" {
		m.NotifyLevel = p.NotifyLevel
	}
	switch e.Type {
	case EventMemberJoined:
		m.LeftAt = nil
		m.BannedAt = nil
		m.JoinedAt = e.CreatedAt
	case EventMemberLeft:
		m.LeftAt = timePtr(e.CreatedAt)
		if p.Banned {
			m.BannedAt = timePtr(e.CreatedAt)
		}
	}
}

func (s *RoomState) addReaction(messageID, emoji, memberID string) {
	byEmoji := s.Reactions[messageID]
	if byEmoji == nil {
		byEmoji = make(map[string]map[string]struct{})
		s.Reactions[messageID] = byEmoji
	}
	members := byEmoji[emoji]
	if members == nil {
		members = make(map[string]struct{})
		byEmoji[emoji] = members
	}
	members[memberID] = struct{}{}
}

func (s *RoomState) removeReaction(messageID, emoji, memberID string) {
	byEmoji := s.Reactions[messageID]
	if byEmoji == nil {
		return
	}
	members := byEmoji[emoji]
	if members == nil {
		return
	}
	delete(members, memberID)
	if len(members) == 0 {
		delete(byEmoji, emoji)
	}
	if len(byEmoji) == 0 {
		delete(s.Reactions, messageID)
	}
}

func (s *RoomState) messageByID(messageID string) *Message {
	for _, m := range s.Messages {
		if m.MessageID == messageID {
			return m
		}
	}
	return nil
}

// OrderedMessages returns the messages in sequence order.
func (s *RoomState) OrderedMessages() []*Message {
	out := make([]*Message, 0, len(s.Messages))
	for _, m := range s.Messages {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// ReactionCounts returns emoji -> count for one message.
func (s *RoomState) ReactionCounts(messageID string) map[string]int {
	out := make(map[string]int)
	for emoji, members := range s.Reactions[messageID] {
		out[emoji] = len(members)
	}
	return out
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
