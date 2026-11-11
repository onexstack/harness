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

package gateway

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/wire"
)

// Conn is one WebSocket connection.
type Conn struct {
	ID       string
	UserID   string
	UserName string
	IsAdmin  bool

	ws  *websocket.Conn
	gw  *Gateway
	hub *Hub
	// ctx carries the request's trace context but not its cancellation: the
	// connection outlives the HTTP handler that upgraded it.
	ctx context.Context

	send      chan []byte
	closed    chan struct{}
	closeOnce sync.Once

	// rooms is guarded by hub.mu, alongside the hub's subscription map.
	rooms map[string]struct{}

	sendLimiter   *rate.Limiter
	typingLimiter *rate.Limiter
	readLimiter   *rate.Limiter
}

func newConn(ctx context.Context, gw *Gateway, hub *Hub, ws *websocket.Conn, id, userID, userName string, isAdmin bool) *Conn {
	return &Conn{
		ID:            id,
		UserID:        userID,
		UserName:      userName,
		IsAdmin:       isAdmin,
		ws:            ws,
		gw:            gw,
		hub:           hub,
		ctx:           ctx,
		send:          make(chan []byte, 1024),
		closed:        make(chan struct{}),
		sendLimiter:   rate.NewLimiter(gw.opts.SendRate, gw.opts.SendBurst),
		typingLimiter: rate.NewLimiter(rate.Every(gw.opts.TypingInterval), 1),
		readLimiter:   rate.NewLimiter(rate.Every(gw.opts.ReadInterval), 2),
	}
}

// enqueue adds a frame to the connection's outbound queue. A durable frame that
// cannot be queued closes the connection: the client reconnects and syncs, which
// is the only way to guarantee it is not silently missing a message. Ephemeral
// frames are dropped under pressure.
func (c *Conn) enqueue(raw []byte, durable bool) {
	select {
	case <-c.closed:
		return
	default:
	}
	select {
	case c.send <- raw:
	default:
		if durable {
			slog.Warn("chatroom: slow client closed", "client_id", c.ID, "user_id", c.UserID)
			c.close()
		}
	}
}

// send marshals and enqueues one frame.
func (c *Conn) sendFrame(frame wire.ServerFrame, durable bool) {
	raw, err := json.Marshal(frame)
	if err != nil {
		slog.Warn("chatroom: marshal server frame", "type", frame.Type, "error", err)
		return
	}
	c.enqueue(raw, durable)
}

func (c *Conn) sendError(id, code, message string, retryable bool) {
	c.sendFrame(wire.ServerFrame{
		V:    wire.ProtocolVersion,
		Type: wire.TypeError,
		ID:   id,
		Payload: wire.ErrorPayload{
			Code:      code,
			Message:   message,
			Retryable: retryable,
		},
	}, true)
}

func (c *Conn) close() {
	c.closeOnce.Do(func() {
		close(c.closed)
		_ = c.ws.Close()
	})
}

func (c *Conn) writePump() {
	ticker := time.NewTicker(c.gw.opts.PingPeriod)
	defer ticker.Stop()

	for {
		select {
		case raw := <-c.send:
			_ = c.ws.SetWriteDeadline(time.Now().Add(c.gw.opts.WriteWait))
			if err := c.ws.WriteMessage(websocket.TextMessage, raw); err != nil {
				c.close()
				return
			}
		case <-ticker.C:
			_ = c.ws.SetWriteDeadline(time.Now().Add(c.gw.opts.WriteWait))
			if err := c.ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				c.close()
				return
			}
		case <-c.closed:
			return
		}
	}
}

func (c *Conn) readPump() {
	c.ws.SetReadLimit(c.gw.opts.MaxFrameBytes)
	_ = c.ws.SetReadDeadline(time.Now().Add(c.gw.opts.PongWait))
	c.ws.SetPongHandler(func(string) error {
		return c.ws.SetReadDeadline(time.Now().Add(c.gw.opts.PongWait))
	})

	for {
		_, raw, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		var frame wire.ClientFrame
		if err := json.Unmarshal(raw, &frame); err != nil {
			c.sendError("", "invalid_argument", "malformed frame", false)
			continue
		}
		c.gw.handle(c, frame)
	}
}
