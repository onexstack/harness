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

package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/app"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/broker"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/store/memory"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

func newService() *app.Service {
	return app.New(memory.New(), broker.NewMemory(), app.DefaultOptions())
}

func owner() app.Actor    { return app.Actor{ID: "u1", Name: "Colin", Kind: core.MemberHuman} }
func other() app.Actor    { return app.Actor{ID: "u2", Name: "Bob", Kind: core.MemberHuman} }
func outsider() app.Actor { return app.Actor{ID: "u3", Name: "Eve", Kind: core.MemberHuman} }

func TestSendIsIdempotentAndRevisionsGuardEdits(t *testing.T) {
	ctx := context.Background()
	svc := newService()
	room, err := svc.CreateRoom(ctx, owner(), app.CreateRoomRequest{
		Name: "dev", JoinPolicy: core.JoinPolicyInvite, AgentIDs: []string{"ops"},
	})
	require.NoError(t, err)
	require.NotEmpty(t, room.RoomID)

	first, err := svc.Send(ctx, owner(), app.SendRequest{
		RoomID: room.RoomID, ClientEventID: "c1", Content: "hello",
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, first.Seq)

	// The same client event id returns the original event and consumes no seq.
	again, err := svc.Send(ctx, owner(), app.SendRequest{
		RoomID: room.RoomID, ClientEventID: "c1", Content: "hello",
	})
	require.NoError(t, err)
	require.EqualValues(t, first.Seq, again.Seq)

	second, err := svc.Send(ctx, owner(), app.SendRequest{
		RoomID: room.RoomID, ClientEventID: "c2", Content: "hello again",
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, second.Seq)

	// A stale revision is refused; the current one is accepted.
	_, err = svc.Edit(ctx, owner(), app.EditRequest{
		RoomID: room.RoomID, MessageID: messageID(t, first), Revision: 99, Content: "nope",
	})
	require.ErrorIs(t, err, core.ErrRevisionConflict)

	edited, err := svc.Edit(ctx, owner(), app.EditRequest{
		RoomID: room.RoomID, MessageID: messageID(t, first), Revision: 1, Content: "hello, world",
	})
	require.NoError(t, err)
	require.EqualValues(t, 3, edited.Seq)

	// Only the sender may edit.
	require.NoError(t, svc.AddMember(ctx, owner(), room.RoomID, "u2", "Bob", core.RoleMember, core.MemberHuman))
	_, err = svc.Edit(ctx, other(), app.EditRequest{
		RoomID: room.RoomID, MessageID: messageID(t, first), Revision: 2, Content: "hijack",
	})
	require.ErrorIs(t, err, core.ErrForbidden)

	deleted, err := svc.Delete(ctx, other(), room.RoomID, messageID(t, first), 2)
	require.ErrorIs(t, err, core.ErrForbidden)

	deleted, err = svc.Delete(ctx, owner(), room.RoomID, messageID(t, first), 2)
	require.NoError(t, err)
	require.EqualValues(t, 5, deleted.Seq)

	msgs, high, err := svc.History(ctx, owner(), room.RoomID, 0, 10)
	require.NoError(t, err)
	require.EqualValues(t, 5, high)
	require.Len(t, msgs, 2)
	require.True(t, msgs[0].Deleted())
	require.Empty(t, msgs[0].Content)
}

func TestMembershipUnreadAndOpenJoin(t *testing.T) {
	ctx := context.Background()
	svc := newService()
	room, err := svc.CreateRoom(ctx, owner(), app.CreateRoomRequest{Name: "dev"})
	require.NoError(t, err)

	_, err = svc.Send(ctx, outsider(), app.SendRequest{RoomID: room.RoomID, Content: "hi"})
	require.ErrorIs(t, err, core.ErrNotMember)

	// An invite-only room refuses a non-member join.
	_, err = svc.Join(ctx, outsider(), room.RoomID, 0, 10)
	require.ErrorIs(t, err, core.ErrNotMember)

	require.NoError(t, svc.AddMember(ctx, owner(), room.RoomID, "u2", "Bob", core.RoleMember, core.MemberHuman))
	for _, text := range []string{"one", "two", "three"} {
		_, err := svc.Send(ctx, other(), app.SendRequest{RoomID: room.RoomID, Content: text})
		require.NoError(t, err)
	}
	rooms, err := svc.Rooms(ctx, owner())
	require.NoError(t, err)
	require.Len(t, rooms, 1)
	require.EqualValues(t, 3, rooms[0].Unread)

	found, err := svc.Search(ctx, owner(), room.RoomID, "two", 10)
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.Equal(t, "two", found[0].Content)

	all, err := svc.Sync(ctx, owner(), room.RoomID, 0, 100)
	require.NoError(t, err)
	require.Len(t, all.Events, 4) // member.joined + three messages
	require.False(t, all.HasMore)

	// Reading to the watermark clears the unread count.
	require.NoError(t, svc.Read(ctx, owner(), room.RoomID, all.HighWatermark))
	rooms, err = svc.Rooms(ctx, owner())
	require.NoError(t, err)
	require.Zero(t, rooms[0].Unread)

	// An open room admits a new member on join.
	open, err := svc.CreateRoom(ctx, owner(), app.CreateRoomRequest{Name: "open", JoinPolicy: core.JoinPolicyOpen})
	require.NoError(t, err)
	res, err := svc.Join(ctx, outsider(), open.RoomID, 0, 10)
	require.NoError(t, err)
	require.True(t, res.Snapshot)
	require.Equal(t, "u3", res.Viewer.MemberID)
	require.Len(t, res.Members, 2)
}

func TestCreateRoomIsIdempotentByClientID(t *testing.T) {
	ctx := context.Background()
	svc := newService()
	req := app.CreateRoomRequest{Name: "dev", ClientRoomID: "client-1"}
	first, err := svc.CreateRoom(ctx, owner(), req)
	require.NoError(t, err)
	second, err := svc.CreateRoom(ctx, owner(), req)
	require.NoError(t, err)
	require.Equal(t, first.RoomID, second.RoomID)
}

func TestReactionAndLeave(t *testing.T) {
	ctx := context.Background()
	svc := newService()
	room, err := svc.CreateRoom(ctx, owner(), app.CreateRoomRequest{Name: "dev"})
	require.NoError(t, err)
	message, err := svc.Send(ctx, owner(), app.SendRequest{RoomID: room.RoomID, Content: "hi"})
	require.NoError(t, err)

	added, err := svc.React(ctx, owner(), room.RoomID, messageID(t, message), "👍", true)
	require.NoError(t, err)
	require.Equal(t, core.EventReactionAdded, added.Type)
	removed, err := svc.React(ctx, owner(), room.RoomID, messageID(t, message), "👍", false)
	require.NoError(t, err)
	require.Equal(t, core.EventReactionRemove, removed.Type)

	// The owner cannot leave an ownerless room.
	require.ErrorIs(t, svc.Leave(ctx, owner(), room.RoomID), core.ErrForbidden)

	require.NoError(t, svc.AddMember(ctx, owner(), room.RoomID, "u2", "Bob", core.RoleMember, core.MemberHuman))
	require.NoError(t, svc.Leave(ctx, other(), room.RoomID))
	rooms, err := svc.Rooms(ctx, other())
	require.NoError(t, err)
	require.Empty(t, rooms)

	_, err = svc.Send(ctx, other(), app.SendRequest{RoomID: room.RoomID, Content: "after leave"})
	require.True(t, errors.Is(err, core.ErrNotMember))
}

func messageID(t *testing.T, ev *core.Event) string {
	t.Helper()
	var p core.MessageCreatedPayload
	require.NoError(t, json.Unmarshal(ev.Payload, &p))
	require.NotEmpty(t, p.MessageID)
	return p.MessageID
}
