// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/gorilla/websocket"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/wire"
)

// RoomStream is a live WebSocket connection to one room. REST is enough for a
// script; a person watching a conversation needs the frames as they happen.
type RoomStream struct {
	conn   *websocket.Conn
	roomID string
	mu     sync.Mutex
}

// RoomFrame is an incoming server frame. Payload stays raw so the caller
// decodes only the frame types it understands.
type RoomFrame struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	RoomID  string          `json:"room_id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// OpenRoom dials /v2/ws and sends hello for one room. The caller reads the
// ready, snapshot/sync and live frames from the returned stream.
func (c *RoomClient) OpenRoom(ctx context.Context, roomID string, afterSeq int64) (*RoomStream, error) {
	u, err := url.Parse(c.serverURL)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	u.Path = "/v2/ws"
	q := u.Query()
	q.Set("token", c.token)
	u.RawQuery = q.Encode()

	header := http.Header{"Authorization": {"Bearer " + c.token}}
	conn, resp, err := websocket.DefaultDialer.DialContext(ctx, u.String(), header)
	if err != nil {
		if resp != nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized {
				return nil, fmt.Errorf("server rejected the token (%s) — run: harness chat login --server %s",
					resp.Status, c.serverURL)
			}
		}
		return nil, err
	}

	stream := &RoomStream{conn: conn, roomID: roomID}
	hello := wire.ClientFrame{
		V:    wire.ProtocolVersion,
		ID:   core.NewID(),
		Type: wire.TypeHello,
		Payload: mustJSON(wire.HelloPayload{
			Client:   "harness-cli",
			Protocol: wire.ProtocolVersion,
			Rooms:    []wire.RoomCursor{{RoomID: roomID, AfterSeq: afterSeq}},
		}),
	}
	if err := stream.write(hello); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return stream, nil
}

// Send posts one message over the live connection.
func (s *RoomStream) Send(content, clientEventID string) error {
	return s.write(wire.ClientFrame{
		V:      wire.ProtocolVersion,
		ID:     core.NewID(),
		Type:   wire.TypeSend,
		RoomID: s.roomID,
		Payload: mustJSON(wire.SendPayload{
			ClientEventID: clientEventID,
			Content:       content,
		}),
	})
}

// Read returns the next server frame.
func (s *RoomStream) Read() (RoomFrame, error) {
	_, raw, err := s.conn.ReadMessage()
	if err != nil {
		return RoomFrame{}, err
	}
	var frame RoomFrame
	if err := json.Unmarshal(raw, &frame); err != nil {
		return RoomFrame{}, err
	}
	return frame, nil
}

// Close closes the connection.
func (s *RoomStream) Close() error {
	return s.conn.Close()
}

func (s *RoomStream) write(frame wire.ClientFrame) error {
	raw, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.WriteMessage(websocket.TextMessage, raw)
}

func mustJSON(v any) json.RawMessage {
	raw, _ := json.Marshal(v)
	return raw
}
