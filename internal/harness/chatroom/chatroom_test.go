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

package chatroom_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/app"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/store/memory"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/auth/bearer"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/wire"
)

const testSecret = "chatroom-test-secret"

func TestChatroomEndToEnd(t *testing.T) {
	ctx := context.Background()
	cr, srv := newStack(t)

	owner := app.Actor{ID: "u1", Name: "Colin", Kind: core.MemberHuman}
	room, err := cr.Service().CreateRoom(ctx, owner, app.CreateRoomRequest{
		Name: "dev", JoinPolicy: core.JoinPolicyInvite,
	})
	require.NoError(t, err)
	require.NoError(t, cr.Service().AddMember(ctx, owner, room.RoomID, "u2", "Bob", core.RoleMember, core.MemberHuman))

	// u1 connects, joins and sends the first message.
	c1 := dial(t, srv.URL, tokenFor(t, "u1", "Colin"))
	writeFrame(t, c1, wire.ClientFrame{V: 2, ID: "h1", Type: wire.TypeHello, Payload: jsonOf(wire.HelloPayload{Protocol: 2})})
	readUntil(t, c1, wire.TypeReady, "h1")

	writeFrame(t, c1, wire.ClientFrame{V: 2, ID: "j1", Type: wire.TypeJoin, Payload: jsonOf(wire.JoinPayload{RoomID: room.RoomID, Tail: 50})})
	snap := readUntil(t, c1, wire.TypeSnapshot, "")
	require.Equal(t, wire.TypeSnapshot, snap.Type)

	writeFrame(t, c1, wire.ClientFrame{
		V: 2, ID: "s1", Type: wire.TypeSend, RoomID: room.RoomID,
		Payload: jsonOf(wire.SendPayload{ClientEventID: "c1", Content: "hello"}),
	})
	var ackSeq, eventSeq int64
	var acked, delivered bool
	for i := 0; i < 10 && !(acked && delivered); i++ {
		f := readFrame(t, c1)
		switch f.Type {
		case wire.TypeAck:
			var p wire.AckPayload
			require.NoError(t, json.Unmarshal(f.Payload, &p))
			ackSeq = p.Seq
			acked = true
		case wire.TypeEvent:
			var ev core.Event
			require.NoError(t, json.Unmarshal(f.Payload, &ev))
			if ev.Type == core.EventMessageCreated && createdPayload(t, ev).Content == "hello" {
				eventSeq = ev.Seq
				delivered = true
			}
		}
	}
	require.True(t, acked, "send must be acknowledged")
	require.True(t, delivered, "send must be delivered as an event")
	require.Equal(t, eventSeq, ackSeq)

	// u2 joins and sees the first message in its snapshot, then receives live
	// events.
	c2 := dial(t, srv.URL, tokenFor(t, "u2", "Bob"))
	writeFrame(t, c2, wire.ClientFrame{
		V: 2, ID: "h2", Type: wire.TypeHello,
		Payload: jsonOf(wire.HelloPayload{Protocol: 2, Rooms: []wire.RoomCursor{{RoomID: room.RoomID}}}),
	})
	readUntil(t, c2, wire.TypeReady, "h2")
	snap2 := readUntil(t, c2, wire.TypeSnapshot, "")
	var sp wire.SnapshotPayload
	require.NoError(t, json.Unmarshal(snap2.Payload, &sp))
	require.Len(t, sp.Messages, 1)
	require.Equal(t, "hello", sp.Messages[0].Content)

	writeFrame(t, c1, wire.ClientFrame{
		V: 2, ID: "s2", Type: wire.TypeSend, RoomID: room.RoomID,
		Payload: jsonOf(wire.SendPayload{ClientEventID: "c2", Content: "second"}),
	})
	live := readUntil(t, c2, wire.TypeEvent, "")
	var liveEvent core.Event
	require.NoError(t, json.Unmarshal(live.Payload, &liveEvent))
	secondSeq := liveEvent.Seq
	require.Greater(t, secondSeq, eventSeq)
	require.Equal(t, "second", createdPayload(t, liveEvent).Content)

	// u2 goes offline while u1 sends a third message; on reconnect its cursor
	// brings back exactly what it missed.
	require.NoError(t, c2.Close())
	writeFrame(t, c1, wire.ClientFrame{
		V: 2, ID: "s3", Type: wire.TypeSend, RoomID: room.RoomID,
		Payload: jsonOf(wire.SendPayload{ClientEventID: "c3", Content: "third"}),
	})
	thirdAck := readUntil(t, c1, wire.TypeAck, "s3")
	var third wire.AckPayload
	require.NoError(t, json.Unmarshal(thirdAck.Payload, &third))
	require.Equal(t, secondSeq+1, third.Seq)

	c3 := dial(t, srv.URL, tokenFor(t, "u2", "Bob"))
	writeFrame(t, c3, wire.ClientFrame{
		V: 2, ID: "h3", Type: wire.TypeHello,
		Payload: jsonOf(wire.HelloPayload{Protocol: 2, Rooms: []wire.RoomCursor{{RoomID: room.RoomID, AfterSeq: secondSeq}}}),
	})
	readUntil(t, c3, wire.TypeReady, "h3")
	batch := readUntil(t, c3, wire.TypeSyncBatch, "")
	var sb wire.SyncBatchPayload
	require.NoError(t, json.Unmarshal(batch.Payload, &sb))
	require.Len(t, sb.Events, 1)
	require.Equal(t, third.Seq, sb.Events[0].Seq)
	require.Equal(t, "third", createdPayload(t, sb.Events[0]).Content)
	require.False(t, sb.HasMore)
}

func dial(t *testing.T, serverURL, token string) *websocket.Conn {
	t.Helper()
	u := "ws" + strings.TrimPrefix(serverURL, "http") + "/v2/ws?token=" + url.QueryEscape(token)
	conn, _, err := websocket.DefaultDialer.Dial(u, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func tokenFor(t *testing.T, userID, name string) string {
	t.Helper()
	claims := bearer.Claims{UserID: userID, Name: name}
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(time.Hour))
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))
	require.NoError(t, err)
	return token
}

func writeFrame(t *testing.T, conn *websocket.Conn, f wire.ClientFrame) {
	t.Helper()
	raw, err := json.Marshal(f)
	require.NoError(t, err)
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	require.NoError(t, conn.WriteMessage(websocket.TextMessage, raw))
}

type serverFrame struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	RoomID  string          `json:"room_id"`
	Payload json.RawMessage `json:"payload"`
}

func readFrame(t *testing.T, conn *websocket.Conn) serverFrame {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, raw, err := conn.ReadMessage()
	require.NoError(t, err)
	var f serverFrame
	require.NoError(t, json.Unmarshal(raw, &f))
	return f
}

func readUntil(t *testing.T, conn *websocket.Conn, typ, id string) serverFrame {
	t.Helper()
	for i := 0; i < 20; i++ {
		f := readFrame(t, conn)
		if f.Type == typ && (id == "" || f.ID == id) {
			return f
		}
	}
	t.Fatalf("frame %q (id %q) not received", typ, id)
	return serverFrame{}
}

func jsonOf(v any) json.RawMessage {
	raw, _ := json.Marshal(v)
	return raw
}

func createdPayload(t *testing.T, ev core.Event) core.MessageCreatedPayload {
	t.Helper()
	var p core.MessageCreatedPayload
	require.NoError(t, json.Unmarshal(ev.Payload, &p))
	return p
}

func TestRESTRoomLifecycle(t *testing.T) {
	_, srv := newStack(t)
	token := tokenFor(t, "u1", "Colin")

	status, body := doJSON(t, http.MethodPost, srv.URL+"/v2/rooms", token, map[string]any{
		"name": "rest-room", "join_policy": "invite",
	})
	require.Equal(t, http.StatusCreated, status, string(body))
	var created struct {
		Room core.Room `json:"room"`
	}
	require.NoError(t, json.Unmarshal(body, &created))
	require.NotEmpty(t, created.Room.RoomID)

	status, body = doJSON(t, http.MethodPost, srv.URL+"/v2/rooms/"+created.Room.RoomID+"/messages", token, map[string]any{
		"client_event_id": "rest-1", "content": "via rest",
	})
	require.Equal(t, http.StatusOK, status, string(body))
	var sent struct {
		Event core.Event `json:"event"`
	}
	require.NoError(t, json.Unmarshal(body, &sent))
	require.Equal(t, "via rest", createdPayload(t, sent.Event).Content)

	status, body = doJSON(t, http.MethodGet, srv.URL+"/v2/rooms/"+created.Room.RoomID+"/messages", token, nil)
	require.Equal(t, http.StatusOK, status, string(body))
	var history struct {
		Messages []core.Message `json:"messages"`
	}
	require.NoError(t, json.Unmarshal(body, &history))
	require.Len(t, history.Messages, 1)

	status, body = doJSON(t, http.MethodGet, srv.URL+"/v2/rooms/"+created.Room.RoomID+"/search?q=rest", token, nil)
	require.Equal(t, http.StatusOK, status, string(body))
	var found struct {
		Messages []core.Message `json:"messages"`
	}
	require.NoError(t, json.Unmarshal(body, &found))
	require.Len(t, found.Messages, 1)

	// A non-member may not join an invite-only room.
	otherToken := tokenFor(t, "u2", "Bob")
	status, _ = doJSON(t, http.MethodPost, srv.URL+"/v2/rooms/"+created.Room.RoomID+"/join", otherToken, nil)
	require.Equal(t, http.StatusForbidden, status)
}

func newStack(t *testing.T) (*chatroom.Chatroom, *httptest.Server) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cr := chatroom.NewWithStore(memory.New(), chatroom.DefaultOptions())
	engine := gin.New()
	v2 := engine.Group("/v2", bearer.AuthWithMode(testSecret, false, ""))
	cr.Register(v2)
	srv := httptest.NewServer(engine)
	t.Cleanup(srv.Close)
	return cr, srv
}

func doJSON(t *testing.T, method, target, token string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, target, reader)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, raw
}
