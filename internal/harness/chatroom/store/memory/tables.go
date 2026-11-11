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

package memory

import (
	"context"
	"reflect"
	"sort"

	"github.com/onexstack/onexstack/pkg/store/where"

	chatstore "code.feizaonet.com/ai/harness/internal/harness/chatroom/store"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// The per-table views below give the in-memory store the same standard surface
// as the PostgreSQL one. Only equality filters are supported: Queries and
// Clauses are GORM expressions and have no meaning against these maps. Every
// production path uses the aggregate or an expansion, so this limit only
// affects the standard methods themselves.

// Rooms returns the standard CRUD surface for rooms.
func (s *Store) Rooms() chatstore.RoomStore { return &roomTable{s} }

// RoomSeqs returns the standard CRUD surface for the per-room counters.
func (s *Store) RoomSeqs() chatstore.RoomSeqStore { return &roomSeqTable{s} }

// Members returns the standard CRUD surface for room members.
func (s *Store) Members() chatstore.MemberStore { return &memberTable{s} }

// Events returns the standard CRUD surface for the event log.
func (s *Store) Events() chatstore.EventStore { return &eventTable{s} }

// Messages returns the standard CRUD surface for the message read model.
func (s *Store) Messages() chatstore.MessageStore { return &messageTable{s} }

// Reactions returns the standard CRUD surface for reactions.
func (s *Store) Reactions() chatstore.ReactionStore { return &reactionTable{s} }

// AIRuns returns the standard CRUD surface for AI runs.
func (s *Store) AIRuns() chatstore.AIRunStore { return &aiRunTable{s} }

type roomTable struct{ s *Store }

var _ chatstore.RoomStore = (*roomTable)(nil)

func (t *roomTable) Create(_ context.Context, obj *core.Room) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	cp := *obj
	t.s.rooms[obj.RoomID] = &cp
	if obj.ClientRoomID != "" {
		t.s.byClient[obj.OwnerID+"\x00"+obj.ClientRoomID] = obj.RoomID
	}
	if _, ok := t.s.seqs[obj.RoomID]; !ok {
		t.s.seqs[obj.RoomID] = 0
	}
	return nil
}

func (t *roomTable) Update(_ context.Context, obj *core.Room) error {
	return t.Create(context.Background(), obj)
}

func (t *roomTable) Delete(_ context.Context, opts *where.Options) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	for id, room := range t.s.rooms {
		if !matches(room, opts, roomField) {
			continue
		}
		delete(t.s.byClient, room.OwnerID+"\x00"+room.ClientRoomID)
		delete(t.s.rooms, id)
		delete(t.s.members, id)
		delete(t.s.seqs, id)
		delete(t.s.events, id)
		delete(t.s.messages, id)
	}
	return nil
}

func (t *roomTable) Get(_ context.Context, opts *where.Options) (*core.Room, error) {
	t.s.mu.RLock()
	defer t.s.mu.RUnlock()
	for _, room := range t.s.rooms {
		if matches(room, opts, roomField) {
			cp := *room
			return &cp, nil
		}
	}
	return nil, core.ErrRoomNotFound
}

func (t *roomTable) List(ctx context.Context, opts *where.Options) (int64, []*core.Room, error) {
	t.s.mu.RLock()
	items := make([]*core.Room, 0, len(t.s.rooms))
	for _, room := range t.s.rooms {
		if matches(room, opts, roomField) {
			cp := *room
			items = append(items, &cp)
		}
	}
	t.s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.Before(items[j].CreatedAt) })
	return pageOf(items, opts)
}

func (t *roomTable) CreateWithMembers(ctx context.Context, room core.Room, members []core.Member) error {
	return t.s.CreateRoom(ctx, room, members)
}

func (t *roomTable) GetByClientID(ctx context.Context, ownerID, clientRoomID string) (*core.Room, error) {
	return t.s.GetRoomByClientID(ctx, ownerID, clientRoomID)
}

func (t *roomTable) ListForMember(ctx context.Context, memberID string) ([]core.RoomSummary, error) {
	return t.s.ListRooms(ctx, memberID)
}

type roomSeqTable struct{ s *Store }

var _ chatstore.RoomSeqStore = (*roomSeqTable)(nil)

func (t *roomSeqTable) Create(_ context.Context, obj *chatstore.RoomSeq) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	t.s.seqs[obj.RoomID] = obj.LastSeq
	return nil
}

func (t *roomSeqTable) Update(_ context.Context, obj *chatstore.RoomSeq) error {
	return t.Create(context.Background(), obj)
}

func (t *roomSeqTable) Delete(_ context.Context, opts *where.Options) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	for roomID := range t.s.seqs {
		if matchesSeq(roomID, opts) {
			delete(t.s.seqs, roomID)
		}
	}
	return nil
}

func (t *roomSeqTable) Get(_ context.Context, opts *where.Options) (*chatstore.RoomSeq, error) {
	t.s.mu.RLock()
	defer t.s.mu.RUnlock()
	for roomID, last := range t.s.seqs {
		if matchesSeq(roomID, opts) {
			return &chatstore.RoomSeq{RoomID: roomID, LastSeq: last}, nil
		}
	}
	return nil, core.ErrRoomNotFound
}

func (t *roomSeqTable) List(
	ctx context.Context, opts *where.Options,
) (int64, []*chatstore.RoomSeq, error) {
	t.s.mu.RLock()
	items := make([]*chatstore.RoomSeq, 0, len(t.s.seqs))
	for roomID, last := range t.s.seqs {
		if matchesSeq(roomID, opts) {
			items = append(items, &chatstore.RoomSeq{RoomID: roomID, LastSeq: last})
		}
	}
	t.s.mu.RUnlock()
	return pageOf(items, opts)
}

func (t *roomSeqTable) LastSeq(ctx context.Context, roomID string) (int64, error) {
	return t.s.LastSeq(ctx, roomID)
}

type memberTable struct{ s *Store }

var _ chatstore.MemberStore = (*memberTable)(nil)

func (t *memberTable) Create(_ context.Context, obj *core.Member) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	if t.s.members[obj.RoomID] == nil {
		t.s.members[obj.RoomID] = make(map[string]*core.Member)
	}
	cp := *obj
	t.s.members[obj.RoomID][obj.MemberID] = &cp
	return nil
}

func (t *memberTable) Update(_ context.Context, obj *core.Member) error {
	return t.Create(context.Background(), obj)
}

func (t *memberTable) Delete(_ context.Context, opts *where.Options) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	for roomID, members := range t.s.members {
		for memberID, member := range members {
			if matches(member, opts, memberField) {
				delete(members, memberID)
			}
		}
		_ = roomID
	}
	return nil
}

func (t *memberTable) Get(_ context.Context, opts *where.Options) (*core.Member, error) {
	t.s.mu.RLock()
	defer t.s.mu.RUnlock()
	for _, members := range t.s.members {
		for _, member := range members {
			if matches(member, opts, memberField) {
				cp := *member
				return &cp, nil
			}
		}
	}
	return nil, core.ErrMemberNotFound
}

func (t *memberTable) List(ctx context.Context, opts *where.Options) (int64, []*core.Member, error) {
	t.s.mu.RLock()
	items := make([]*core.Member, 0)
	for _, members := range t.s.members {
		for _, member := range members {
			if matches(member, opts, memberField) {
				cp := *member
				items = append(items, &cp)
			}
		}
	}
	t.s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool { return items[i].JoinedAt.Before(items[j].JoinedAt) })
	return pageOf(items, opts)
}

func (t *memberTable) ListActive(ctx context.Context, roomID string) ([]core.Member, error) {
	return t.s.ListMembers(ctx, roomID)
}

func (t *memberTable) AdvanceRead(ctx context.Context, roomID, memberID string, seq int64) error {
	return t.s.AdvanceRead(ctx, roomID, memberID, seq)
}

type eventTable struct{ s *Store }

var _ chatstore.EventStore = (*eventTable)(nil)

func (t *eventTable) Create(_ context.Context, obj *core.Event) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	cp := *obj
	t.s.events[obj.RoomID] = append(t.s.events[obj.RoomID], cp)
	if obj.Seq > t.s.seqs[obj.RoomID] {
		t.s.seqs[obj.RoomID] = obj.Seq
	}
	return nil
}

func (t *eventTable) Update(_ context.Context, obj *core.Event) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	for i := range t.s.events[obj.RoomID] {
		if t.s.events[obj.RoomID][i].Seq == obj.Seq {
			t.s.events[obj.RoomID][i] = *obj
			return nil
		}
	}
	return nil
}

func (t *eventTable) Delete(_ context.Context, opts *where.Options) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	for roomID, events := range t.s.events {
		kept := events[:0]
		for i := range events {
			if !matches(&events[i], opts, eventField) {
				kept = append(kept, events[i])
			}
		}
		t.s.events[roomID] = kept
	}
	return nil
}

func (t *eventTable) Get(_ context.Context, opts *where.Options) (*core.Event, error) {
	t.s.mu.RLock()
	defer t.s.mu.RUnlock()
	for _, events := range t.s.events {
		for i := range events {
			if matches(&events[i], opts, eventField) {
				cp := events[i]
				return &cp, nil
			}
		}
	}
	return nil, core.ErrRoomNotFound
}

func (t *eventTable) List(ctx context.Context, opts *where.Options) (int64, []*core.Event, error) {
	t.s.mu.RLock()
	items := make([]*core.Event, 0)
	for _, events := range t.s.events {
		for i := range events {
			if matches(&events[i], opts, eventField) {
				cp := events[i]
				items = append(items, &cp)
			}
		}
	}
	t.s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].RoomID != items[j].RoomID {
			return items[i].RoomID < items[j].RoomID
		}
		return items[i].Seq < items[j].Seq
	})
	return pageOf(items, opts)
}

func (t *eventTable) Append(ctx context.Context, cmd core.AppendCommand) (*core.Event, error) {
	return t.s.Append(ctx, cmd)
}

func (t *eventTable) ListAfter(
	ctx context.Context, roomID string, afterSeq, highWatermark int64, limit int,
) ([]core.Event, error) {
	return t.s.ListEventsAfter(ctx, roomID, afterSeq, highWatermark, limit)
}

type messageTable struct{ s *Store }

var _ chatstore.MessageStore = (*messageTable)(nil)

func (t *messageTable) Create(_ context.Context, obj *core.Message) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	cp := *obj
	t.s.messages[obj.RoomID] = append(t.s.messages[obj.RoomID], &cp)
	t.s.byMsgID[obj.MessageID] = &cp
	return nil
}

func (t *messageTable) Update(_ context.Context, obj *core.Message) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	for i := range t.s.messages[obj.RoomID] {
		if t.s.messages[obj.RoomID][i].Seq == obj.Seq {
			cp := *obj
			t.s.messages[obj.RoomID][i] = &cp
			t.s.byMsgID[obj.MessageID] = &cp
			return nil
		}
	}
	return nil
}

func (t *messageTable) Delete(_ context.Context, opts *where.Options) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	for roomID, messages := range t.s.messages {
		kept := messages[:0]
		for _, message := range messages {
			if matches(message, opts, messageField) {
				delete(t.s.byMsgID, message.MessageID)
				continue
			}
			kept = append(kept, message)
		}
		t.s.messages[roomID] = kept
	}
	return nil
}

func (t *messageTable) Get(_ context.Context, opts *where.Options) (*core.Message, error) {
	t.s.mu.RLock()
	defer t.s.mu.RUnlock()
	for _, messages := range t.s.messages {
		for _, message := range messages {
			if matches(message, opts, messageField) {
				cp := *message
				return &cp, nil
			}
		}
	}
	return nil, core.ErrMessageNotFound
}

func (t *messageTable) List(ctx context.Context, opts *where.Options) (int64, []*core.Message, error) {
	t.s.mu.RLock()
	items := make([]*core.Message, 0)
	for _, messages := range t.s.messages {
		for _, message := range messages {
			if matches(message, opts, messageField) {
				cp := *message
				items = append(items, &cp)
			}
		}
	}
	t.s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].RoomID != items[j].RoomID {
			return items[i].RoomID < items[j].RoomID
		}
		return items[i].Seq < items[j].Seq
	})
	return pageOf(items, opts)
}

func (t *messageTable) ListBefore(
	ctx context.Context, roomID string, beforeSeq, highWatermark int64, limit int,
) ([]core.Message, error) {
	return t.s.ListMessagesBefore(ctx, roomID, beforeSeq, highWatermark, limit)
}

func (t *messageTable) Search(ctx context.Context, roomID, query string, limit int) ([]core.Message, error) {
	return t.s.SearchMessages(ctx, roomID, query, limit)
}

func (t *messageTable) GetByID(ctx context.Context, roomID, messageID string) (*core.Message, error) {
	return t.s.GetMessage(ctx, roomID, messageID)
}

type reactionTable struct{ s *Store }

var _ chatstore.ReactionStore = (*reactionTable)(nil)

func reactionKey(r *chatstore.Reaction) string {
	return r.RoomID + "\x00" + r.MessageID + "\x00" + r.MemberID + "\x00" + r.Emoji
}

func (t *reactionTable) Create(_ context.Context, obj *chatstore.Reaction) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	cp := *obj
	t.s.reactions[reactionKey(obj)] = &cp
	return nil
}

func (t *reactionTable) Update(_ context.Context, obj *chatstore.Reaction) error {
	return t.Create(context.Background(), obj)
}

func (t *reactionTable) Delete(_ context.Context, opts *where.Options) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	for key, reaction := range t.s.reactions {
		if matches(reaction, opts, reactionField) {
			delete(t.s.reactions, key)
		}
	}
	return nil
}

func (t *reactionTable) Get(_ context.Context, opts *where.Options) (*chatstore.Reaction, error) {
	t.s.mu.RLock()
	defer t.s.mu.RUnlock()
	for _, reaction := range t.s.reactions {
		if matches(reaction, opts, reactionField) {
			cp := *reaction
			return &cp, nil
		}
	}
	return nil, core.ErrMessageNotFound
}

func (t *reactionTable) List(
	ctx context.Context, opts *where.Options,
) (int64, []*chatstore.Reaction, error) {
	t.s.mu.RLock()
	items := make([]*chatstore.Reaction, 0, len(t.s.reactions))
	for _, reaction := range t.s.reactions {
		if matches(reaction, opts, reactionField) {
			cp := *reaction
			items = append(items, &cp)
		}
	}
	t.s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.Before(items[j].CreatedAt) })
	return pageOf(items, opts)
}

type aiRunTable struct{ s *Store }

var _ chatstore.AIRunStore = (*aiRunTable)(nil)

func (t *aiRunTable) Create(_ context.Context, obj *chatstore.AIRun) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	cp := *obj
	t.s.aiRuns[obj.RunID] = &cp
	return nil
}

func (t *aiRunTable) Update(_ context.Context, obj *chatstore.AIRun) error {
	return t.Create(context.Background(), obj)
}

func (t *aiRunTable) Delete(_ context.Context, opts *where.Options) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	for id, run := range t.s.aiRuns {
		if matches(run, opts, aiRunField) {
			delete(t.s.aiRuns, id)
		}
	}
	return nil
}

func (t *aiRunTable) Get(_ context.Context, opts *where.Options) (*chatstore.AIRun, error) {
	t.s.mu.RLock()
	defer t.s.mu.RUnlock()
	for _, run := range t.s.aiRuns {
		if matches(run, opts, aiRunField) {
			cp := *run
			return &cp, nil
		}
	}
	return nil, core.ErrRoomNotFound
}

func (t *aiRunTable) List(ctx context.Context, opts *where.Options) (int64, []*chatstore.AIRun, error) {
	t.s.mu.RLock()
	items := make([]*chatstore.AIRun, 0, len(t.s.aiRuns))
	for _, run := range t.s.aiRuns {
		if matches(run, opts, aiRunField) {
			cp := *run
			items = append(items, &cp)
		}
	}
	t.s.mu.RUnlock()
	return pageOf(items, opts)
}

// matches reports whether obj satisfies every equality filter in opts.
func matches[T any](obj *T, opts *where.Options, field func(*T, any) (any, bool)) bool {
	if opts == nil {
		return true
	}
	for key, want := range opts.Filters {
		got, ok := field(obj, key)
		if !ok || !reflect.DeepEqual(got, want) {
			return false
		}
	}
	return true
}

// pageOf applies opts' offset/limit to a materialised list.
func pageOf[T any](items []*T, opts *where.Options) (int64, []*T, error) {
	total := int64(len(items))
	if opts == nil || opts.Limit <= 0 {
		return total, items, nil
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= len(items) {
		return total, []*T{}, nil
	}
	end := offset + opts.Limit
	if end > len(items) {
		end = len(items)
	}
	return total, items[offset:end], nil
}

func roomField(r *core.Room, key any) (any, bool) {
	switch key {
	case "room_id":
		return r.RoomID, true
	case "owner_id":
		return r.OwnerID, true
	case "name":
		return r.Name, true
	case "client_room_id":
		return r.ClientRoomID, true
	}
	return nil, false
}

func memberField(m *core.Member, key any) (any, bool) {
	switch key {
	case "room_id":
		return m.RoomID, true
	case "member_id":
		return m.MemberID, true
	case "member_type":
		return m.MemberType, true
	case "role":
		return m.Role, true
	}
	return nil, false
}

func eventField(e *core.Event, key any) (any, bool) {
	switch key {
	case "room_id":
		return e.RoomID, true
	case "seq":
		return e.Seq, true
	case "type":
		return string(e.Type), true
	case "actor_id":
		return e.ActorID, true
	}
	return nil, false
}

func messageField(m *core.Message, key any) (any, bool) {
	switch key {
	case "room_id":
		return m.RoomID, true
	case "seq":
		return m.Seq, true
	case "message_id":
		return m.MessageID, true
	case "sender_id":
		return m.SenderID, true
	}
	return nil, false
}

func reactionField(r *chatstore.Reaction, key any) (any, bool) {
	switch key {
	case "room_id":
		return r.RoomID, true
	case "message_id":
		return r.MessageID, true
	case "member_id":
		return r.MemberID, true
	case "emoji":
		return r.Emoji, true
	}
	return nil, false
}

func aiRunField(r *chatstore.AIRun, key any) (any, bool) {
	switch key {
	case "run_id":
		return r.RunID, true
	case "room_id":
		return r.RoomID, true
	case "status":
		return r.Status, true
	case "agent_name":
		return r.AgentName, true
	}
	return nil, false
}

func matchesSeq(roomID string, opts *where.Options) bool {
	if opts == nil {
		return true
	}
	for key, want := range opts.Filters {
		if key != "room_id" {
			return false
		}
		if !reflect.DeepEqual(roomID, want) {
			return false
		}
	}
	return true
}
