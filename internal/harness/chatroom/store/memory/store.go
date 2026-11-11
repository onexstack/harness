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

// Package memory is the in-memory Store used by tests and by a deployment that
// wants to try the chatroom without a database. It implements the same
// semantics as the PostgreSQL store: per-room sequence numbers, idempotent
// client event ids, and read-model updates in the same critical section as the
// event append.
package memory

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/onexstack/onexstack/pkg/ptr"

	chatstore "code.feizaonet.com/ai/harness/internal/harness/chatroom/store"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// Store is an in-memory implementation of app.Store.
type Store struct {
	mu        sync.RWMutex
	rooms     map[string]*core.Room
	byClient  map[string]string // ownerID + "\x00" + clientRoomID -> roomID
	members   map[string]map[string]*core.Member
	seqs      map[string]int64
	events    map[string][]core.Event
	messages  map[string][]*core.Message
	byMsgID   map[string]*core.Message
	reactions map[string]*chatstore.Reaction
	aiRuns    map[string]*chatstore.AIRun
}

// New returns an empty store.
func New() *Store {
	return &Store{
		rooms:     make(map[string]*core.Room),
		byClient:  make(map[string]string),
		members:   make(map[string]map[string]*core.Member),
		seqs:      make(map[string]int64),
		events:    make(map[string][]core.Event),
		messages:  make(map[string][]*core.Message),
		byMsgID:   make(map[string]*core.Message),
		reactions: make(map[string]*chatstore.Reaction),
		aiRuns:    make(map[string]*chatstore.AIRun),
	}
}

// Migrate is a no-op.
func (s *Store) Migrate(context.Context) error { return nil }

// CreateRoom inserts a room and its initial members.
func (s *Store) CreateRoom(_ context.Context, room core.Room, members []core.Member) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rooms[room.RoomID]; ok {
		return core.ErrConflict
	}
	r := room
	s.rooms[room.RoomID] = &r
	if room.ClientRoomID != "" {
		s.byClient[room.OwnerID+"\x00"+room.ClientRoomID] = room.RoomID
	}
	s.members[room.RoomID] = make(map[string]*core.Member, len(members))
	for i := range members {
		m := members[i]
		s.members[room.RoomID][m.MemberID] = &m
	}
	return nil
}

// GetRoom returns one room.
func (s *Store) GetRoom(_ context.Context, roomID string) (*core.Room, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return nil, core.ErrRoomNotFound
	}
	return ptr.Clone(room), nil
}

// GetRoomByClientID returns a room created with an idempotency key.
func (s *Store) GetRoomByClientID(_ context.Context, ownerID, clientRoomID string) (*core.Room, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	roomID, ok := s.byClient[ownerID+"\x00"+clientRoomID]
	if !ok {
		return nil, core.ErrRoomNotFound
	}
	return ptr.Clone(s.rooms[roomID]), nil
}

// ListRooms returns the rooms a member is still in.
func (s *Store) ListRooms(_ context.Context, memberID string) ([]core.RoomSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]core.RoomSummary, 0)
	for roomID, members := range s.members {
		m := members[memberID]
		if m == nil || !m.Active() {
			continue
		}
		room := s.rooms[roomID]
		if room == nil || room.ArchivedAt != nil {
			continue
		}
		summary := core.RoomSummary{Room: *room, LastSeq: s.seqs[roomID]}
		for _, message := range s.messages[roomID] {
			if message.Seq <= m.LastReadSeq || message.SenderID == memberID || message.Deleted() {
				continue
			}
			summary.Unread++
		}
		summary.MentionUnread = m.LastMentionSeq > m.LastReadSeq
		if msgs := s.messages[roomID]; len(msgs) > 0 {
			last := msgs[len(msgs)-1]
			summary.LastMessageSeq = last.Seq
			at := last.CreatedAt
			summary.LastMessageAt = &at
			summary.LastPreview = preview(last)
		}
		out = append(out, summary)
	}
	sort.Slice(out, func(i, j int) bool {
		ti := ptr.FromOr(out[i].LastMessageAt, out[i].Room.CreatedAt)
		tj := ptr.FromOr(out[j].LastMessageAt, out[j].Room.CreatedAt)
		return ti.After(tj)
	})
	return out, nil
}

// GetMember returns one member.
func (s *Store) GetMember(_ context.Context, roomID, memberID string) (*core.Member, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.members[roomID][memberID]
	if m == nil {
		return nil, core.ErrMemberNotFound
	}
	return ptr.Clone(m), nil
}

// ListMembers returns a room's roster.
func (s *Store) ListMembers(_ context.Context, roomID string) ([]core.Member, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]core.Member, 0, len(s.members[roomID]))
	for _, m := range s.members[roomID] {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].JoinedAt.Before(out[j].JoinedAt) })
	return out, nil
}

// AdvanceRead moves the read watermark forward, never back.
func (s *Store) AdvanceRead(_ context.Context, roomID, memberID string, seq int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.members[roomID][memberID]
	if m == nil {
		return core.ErrMemberNotFound
	}
	if seq > m.LastReadSeq {
		m.LastReadSeq = seq
	}
	return nil
}

// Append records one event and applies its read-model changes.
func (s *Store) Append(_ context.Context, cmd core.AppendCommand) (*core.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.rooms[cmd.RoomID]; !ok {
		return nil, core.ErrRoomNotFound
	}
	if cmd.ClientEventID != "" {
		for i := range s.events[cmd.RoomID] {
			ev := s.events[cmd.RoomID][i]
			if ev.ActorID == cmd.ActorID && ev.ClientEventID == cmd.ClientEventID {
				c := ev
				return &c, nil
			}
		}
	}

	payload, err := json.Marshal(cmd.Payload)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	seq := s.seqs[cmd.RoomID] + 1
	ev := core.Event{
		RoomID:        cmd.RoomID,
		Seq:           seq,
		Type:          cmd.Type,
		ActorID:       cmd.ActorID,
		ClientEventID: cmd.ClientEventID,
		Payload:       payload,
		CreatedAt:     now,
	}
	s.seqs[cmd.RoomID] = seq
	s.events[cmd.RoomID] = append(s.events[cmd.RoomID], ev)
	if err := s.apply(ev, cmd.Payload, now); err != nil {
		return nil, err
	}
	return &ev, nil
}

func (s *Store) apply(ev core.Event, payload any, now time.Time) error {
	switch p := payload.(type) {
	case core.MessageCreatedPayload:
		message := &core.Message{
			RoomID:      ev.RoomID,
			Seq:         ev.Seq,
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
			CreatedAt:   now,
		}
		s.messages[ev.RoomID] = append(s.messages[ev.RoomID], message)
		s.byMsgID[p.MessageID] = message
		for _, mention := range p.Mentions {
			if m := s.members[ev.RoomID][mention]; m != nil && ev.Seq > m.LastMentionSeq {
				m.LastMentionSeq = ev.Seq
			}
		}
	case core.MessageEditedPayload:
		if message := s.byMsgID[p.MessageID]; message != nil {
			message.Content = p.Content
			message.Attachments = p.Attachments
			message.Revision = p.Revision
			at := p.EditedAt
			message.EditedAt = &at
		}
	case core.MessageDeletedPayload:
		if message := s.byMsgID[p.MessageID]; message != nil {
			message.Content = ""
			message.Attachments = nil
			message.Revision = p.Revision
			at := p.DeletedAt
			message.DeletedAt = &at
		}
	case core.MemberPayload:
		roomMembers := s.members[ev.RoomID]
		if roomMembers == nil {
			roomMembers = make(map[string]*core.Member)
			s.members[ev.RoomID] = roomMembers
		}
		m := roomMembers[p.MemberID]
		if m == nil {
			m = &core.Member{
				RoomID:      ev.RoomID,
				MemberID:    p.MemberID,
				MemberType:  p.MemberType,
				DisplayName: p.DisplayName,
				Role:        p.Role,
				NotifyLevel: p.NotifyLevel,
				JoinedAt:    now,
			}
			roomMembers[p.MemberID] = m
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
		switch ev.Type {
		case core.EventMemberJoined:
			m.LeftAt = nil
			m.BannedAt = nil
			m.JoinedAt = now
		case core.EventMemberLeft:
			at := now
			m.LeftAt = &at
			if p.Banned {
				m.BannedAt = &at
			}
		}
	case core.RoomUpdatedPayload:
		room := s.rooms[ev.RoomID]
		if room == nil {
			return nil
		}
		if p.Name != nil {
			room.Name = *p.Name
		}
		if p.Topic != nil {
			room.Topic = *p.Topic
		}
		if p.JoinPolicy != nil {
			room.JoinPolicy = *p.JoinPolicy
		}
		if len(p.AIPolicy) > 0 {
			room.AIPolicy = p.AIPolicy
		}
		room.UpdatedAt = now
	}
	return nil
}

// LastSeq returns a room's high watermark.
func (s *Store) LastSeq(_ context.Context, roomID string) (int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.rooms[roomID]; !ok {
		return 0, core.ErrRoomNotFound
	}
	return s.seqs[roomID], nil
}

// ListEventsAfter returns durable events in sequence order.
func (s *Store) ListEventsAfter(_ context.Context, roomID string, afterSeq, highWatermark int64, limit int) ([]core.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]core.Event, 0, limit)
	for _, ev := range s.events[roomID] {
		if ev.Seq <= afterSeq || ev.Seq > highWatermark {
			continue
		}
		out = append(out, ev)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// ListMessagesBefore returns up to limit messages before a sequence, oldest
// first.
func (s *Store) ListMessagesBefore(_ context.Context, roomID string, beforeSeq, highWatermark int64, limit int) ([]core.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	msgs := s.messages[roomID]
	out := make([]core.Message, 0, limit)
	for i := len(msgs) - 1; i >= 0 && len(out) < limit; i-- {
		m := msgs[i]
		if m.Seq >= beforeSeq || m.Seq > highWatermark {
			continue
		}
		out = append(out, *m)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// GetMessage returns a message by id.
func (s *Store) GetMessage(_ context.Context, roomID, messageID string) (*core.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	message := s.byMsgID[messageID]
	if message == nil || message.RoomID != roomID {
		return nil, core.ErrMessageNotFound
	}
	return ptr.Clone(message), nil
}

// SearchMessages returns the newest matching messages first.
func (s *Store) SearchMessages(_ context.Context, roomID, query string, limit int) ([]core.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := strings.ToLower(query)
	out := make([]core.Message, 0, limit)
	msgs := s.messages[roomID]
	for i := len(msgs) - 1; i >= 0 && len(out) < limit; i-- {
		m := msgs[i]
		if m.Deleted() || !strings.Contains(strings.ToLower(m.Content), q) {
			continue
		}
		out = append(out, *m)
	}
	return out, nil
}

func preview(m *core.Message) string {
	if m == nil || m.Deleted() {
		return ""
	}
	runes := []rune(m.Content)
	if len(runes) > 160 {
		return string(runes[:160])
	}
	return m.Content
}
