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
	"testing"
	"time"

	"github.com/onexstack/onexstack/pkg/store/where"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// TestStandardTableSurface pins the per-table accessors against the in-memory
// implementation: create, read by filter, page, update, delete.
func TestStandardTableSurface(t *testing.T) {
	ctx := context.Background()
	s := New()
	now := time.Now().UTC()

	for _, room := range []core.Room{
		{RoomID: core.NewID(), Name: "alpha", Visibility: core.VisibilityPrivate, OwnerID: "u1", CreatedAt: now, UpdatedAt: now},
		{RoomID: core.NewID(), Name: "beta", Visibility: core.VisibilityPrivate, OwnerID: "u1", CreatedAt: now.Add(time.Second), UpdatedAt: now},
	} {
		if err := s.Rooms().Create(ctx, &room); err != nil {
			t.Fatalf("create room: %v", err)
		}
	}

	total, rooms, err := s.Rooms().List(ctx, where.NewWhere().O(1).L(1))
	if err != nil {
		t.Fatalf("list rooms: %v", err)
	}
	if total != 2 || len(rooms) != 1 || rooms[0].Name != "beta" {
		t.Fatalf("list rooms: total=%d rooms=%v", total, rooms)
	}

	room, err := s.Rooms().Get(ctx, where.F("name", "alpha"))
	if err != nil {
		t.Fatalf("get room: %v", err)
	}
	if room.Name != "alpha" {
		t.Fatalf("get room: %q", room.Name)
	}

	room.Name = "alpha-edited"
	if err := s.Rooms().Update(ctx, room); err != nil {
		t.Fatalf("update room: %v", err)
	}
	room, err = s.Rooms().Get(ctx, where.F("room_id", room.RoomID))
	if err != nil || room.Name != "alpha-edited" {
		t.Fatalf("get after update: (%v, %v)", room, err)
	}

	if err := s.Rooms().Delete(ctx, where.F("name", "alpha-edited")); err != nil {
		t.Fatalf("delete room: %v", err)
	}
	if _, err := s.Rooms().Get(ctx, where.F("name", "alpha-edited")); err == nil {
		t.Fatal("deleted room is still readable")
	}
}

// TestAppendIsVisibleThroughStandardStores pins that the event/message row
// stores see what the aggregate Append wrote.
func TestAppendIsVisibleThroughStandardStores(t *testing.T) {
	ctx := context.Background()
	s := New()
	now := time.Now().UTC()
	room := core.Room{
		RoomID: core.NewID(), Name: "events", Visibility: core.VisibilityPrivate,
		JoinPolicy: core.JoinPolicyInvite, OwnerID: "u1", CreatedAt: now, UpdatedAt: now,
	}
	if err := s.Rooms().CreateWithMembers(ctx, room, []core.Member{{
		RoomID: room.RoomID, MemberID: "u1", MemberType: core.MemberHuman,
		Role: core.RoleOwner, JoinedAt: now,
	}}); err != nil {
		t.Fatalf("create room: %v", err)
	}

	ev, err := s.Events().Append(ctx, core.AppendCommand{
		RoomID:  room.RoomID,
		ActorID: "u1",
		Type:    core.EventMessageCreated,
		Payload: core.MessageCreatedPayload{
			V: core.PayloadVersion, MessageID: core.NewID(), SenderID: "u1",
			SenderType: core.MemberHuman, ContentType: "text", Content: "hello",
		},
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if ev.Seq != 1 {
		t.Fatalf("append seq = %d", ev.Seq)
	}

	total, events, err := s.Events().List(ctx, where.F("room_id", room.RoomID))
	if err != nil || total != 1 || len(events) != 1 {
		t.Fatalf("list events: total=%d events=%v err=%v", total, events, err)
	}

	total, messages, err := s.Messages().List(ctx, where.F("room_id", room.RoomID))
	if err != nil || total != 1 || len(messages) != 1 || messages[0].Content != "hello" {
		t.Fatalf("list messages: total=%d messages=%v err=%v", total, messages, err)
	}

	seq, err := s.RoomSeqs().LastSeq(ctx, room.RoomID)
	if err != nil || seq != 1 {
		t.Fatalf("last seq = %d, %v", seq, err)
	}
}
