// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package chat_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	chatpkg "code.feizaonet.com/ai/harness/internal/harness/chat"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
	"code.feizaonet.com/ai/harness/internal/harness/chatroomtest"
)

const roomClientSecret = "room-client-test-secret"

func TestRoomClientAgainstServer(t *testing.T) {
	ctx := context.Background()

	ts := chatroomtest.New(chatroomtest.Options{Secret: roomClientSecret})
	srv := httptest.NewServer(ts.Handler())
	defer srv.Close()

	ownerToken, err := ts.Token("u1", "Colin")
	require.NoError(t, err)
	owner := chatpkg.NewRoomClient(srv.URL, ownerToken)
	room, err := owner.CreateRoom(ctx, chatpkg.CreateRoomRequest{Name: "cli-room"})
	require.NoError(t, err)
	require.NotEmpty(t, room.RoomID)

	sent, err := owner.Send(ctx, room.RoomID, "hello from the cli", "c1")
	require.NoError(t, err)
	require.EqualValues(t, 1, sent.Seq)

	msgs, err := owner.History(ctx, room.RoomID, 0, 10)
	require.NoError(t, err)
	require.Len(t, msgs, 1)
	require.Equal(t, "hello from the cli", msgs[0].Content)

	found, err := owner.Search(ctx, room.RoomID, "cli", 10)
	require.NoError(t, err)
	require.Len(t, found, 1)

	rooms, err := owner.ListRooms(ctx)
	require.NoError(t, err)
	require.Len(t, rooms, 1)

	require.NoError(t, owner.AddMember(ctx, room.RoomID, "u2", "Bob", core.RoleMember, core.MemberHuman))

	otherToken, err := ts.Token("u2", "Bob")
	require.NoError(t, err)
	other := chatpkg.NewRoomClient(srv.URL, otherToken)
	joined, err := other.JoinRoom(ctx, room.RoomID)
	require.NoError(t, err)
	require.Equal(t, "u2", joined.Viewer.MemberID)
	require.Len(t, joined.Messages, 1)
	require.Equal(t, "hello from the cli", joined.Messages[0].Content)

	require.NoError(t, other.Leave(ctx, room.RoomID))
	_, err = other.History(ctx, room.RoomID, 0, 10)
	require.Error(t, err, "a former member must not read the room")
}
