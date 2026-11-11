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

package core_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

func TestReducerAppliesEventsAndIsIdempotent(t *testing.T) {
	room := core.Room{RoomID: "r1", Name: "dev", JoinPolicy: core.JoinPolicyInvite}
	state := core.NewRoomState(room)
	now := time.Now().UTC()
	topic := "ops"

	events := []core.Event{
		event(1, core.EventMemberJoined, now, core.MemberPayload{
			V: 1, MemberID: "u1", MemberType: core.MemberHuman, DisplayName: "Colin", Role: core.RoleOwner,
		}),
		event(2, core.EventMessageCreated, now, core.MessageCreatedPayload{
			V: 1, MessageID: "m1", SenderID: "u1", SenderType: core.MemberHuman,
			SenderName: "Colin", ContentType: "text", Content: "hello",
		}),
		event(3, core.EventReactionAdded, now, core.ReactionPayload{
			V: 1, MessageID: "m1", Emoji: "👍", On: true,
		}),
		event(4, core.EventMessageEdited, now, core.MessageEditedPayload{
			V: 1, MessageID: "m1", Revision: 2, Content: "hello, world", EditedAt: now,
		}),
		event(5, core.EventMessageDeleted, now, core.MessageDeletedPayload{
			V: 1, MessageID: "m1", Revision: 3, DeletedAt: now,
		}),
		event(6, core.EventRoomUpdated, now, core.RoomUpdatedPayload{V: 1, Topic: &topic}),
		event(7, core.EventType("future.unknown"), now, map[string]any{"v": 1}),
	}

	for _, e := range events {
		require.NoError(t, state.Apply(e))
	}

	require.Equal(t, int64(7), state.Cursor)
	require.Equal(t, "ops", state.Room.Topic)
	require.Equal(t, "Colin", state.Members["u1"].DisplayName)
	require.Equal(t, core.RoleOwner, state.Members["u1"].Role)

	message := state.Messages[2]
	require.NotNil(t, message)
	require.Equal(t, "m1", message.MessageID)
	require.True(t, message.Deleted())
	require.Empty(t, message.Content)
	require.Equal(t, 3, message.Revision)
	require.Equal(t, map[string]int{"👍": 1}, state.ReactionCounts("m1"))

	// Replaying the same events must not change anything: this is what makes a
	// sync page that overlaps the live stream harmless.
	snapshot := map[int64]core.Message{}
	for seq, m := range state.Messages {
		snapshot[seq] = *m
	}
	for _, e := range events {
		require.NoError(t, state.Apply(e))
	}
	require.Equal(t, int64(7), state.Cursor)
	for seq, want := range snapshot {
		require.Equal(t, want, *state.Messages[seq])
	}
}

func TestReducerIgnoresOutOfOrderOlderEvents(t *testing.T) {
	state := core.NewRoomState(core.Room{RoomID: "r1"})
	require.NoError(t, state.Apply(event(5, core.EventMessageCreated, time.Now(), core.MessageCreatedPayload{
		V: 1, MessageID: "m5", SenderID: "u1", SenderType: core.MemberHuman, ContentType: "text", Content: "five",
	})))
	require.NoError(t, state.Apply(event(4, core.EventMessageCreated, time.Now(), core.MessageCreatedPayload{
		V: 1, MessageID: "m4", SenderID: "u1", SenderType: core.MemberHuman, ContentType: "text", Content: "four",
	})))
	require.Equal(t, int64(5), state.Cursor)
	require.Len(t, state.Messages, 1)
	require.NotNil(t, state.Messages[5])
}

func event(seq int64, typ core.EventType, at time.Time, payload any) core.Event {
	raw, _ := json.Marshal(payload)
	return core.Event{
		RoomID: "r1", Seq: seq, Type: typ, ActorID: "u1", Payload: raw, CreatedAt: at,
	}
}
