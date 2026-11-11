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

// Package gateway owns the WebSocket transport. It decodes frames, authenticates
// the connection once, and delegates every command to the application service;
// it stores no room state of its own beyond the local subscription table.
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/app"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/broker"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/identity"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/wire"
)

// Options are the transport bounds.
type Options struct {
	MaxFrameBytes   int64
	MaxTextBytes    int
	MaxRoomsPerConn int
	Heartbeat       time.Duration
	PingPeriod      time.Duration
	WriteWait       time.Duration
	PongWait        time.Duration
	AllowedOrigins  []string
	SendRate        rate.Limit
	SendBurst       int
	TypingInterval  time.Duration
	ReadInterval    time.Duration
}

// DefaultOptions returns the local-deployment defaults.
func DefaultOptions() Options {
	return Options{
		MaxFrameBytes:   512 << 10,
		MaxTextBytes:    32 << 10,
		MaxRoomsPerConn: 100,
		Heartbeat:       30 * time.Second,
		PingPeriod:      25 * time.Second,
		WriteWait:       10 * time.Second,
		PongWait:        60 * time.Second,
		SendRate:        rate.Limit(20),
		SendBurst:       40,
		TypingInterval:  2 * time.Second,
		ReadInterval:    time.Second,
	}
}

func (o *Options) normalize() {
	d := DefaultOptions()
	if o.MaxFrameBytes <= 0 {
		o.MaxFrameBytes = d.MaxFrameBytes
	}
	if o.MaxTextBytes <= 0 {
		o.MaxTextBytes = d.MaxTextBytes
	}
	if o.MaxRoomsPerConn <= 0 {
		o.MaxRoomsPerConn = d.MaxRoomsPerConn
	}
	if o.Heartbeat <= 0 {
		o.Heartbeat = d.Heartbeat
	}
	if o.PingPeriod <= 0 {
		o.PingPeriod = d.PingPeriod
	}
	if o.WriteWait <= 0 {
		o.WriteWait = d.WriteWait
	}
	if o.PongWait <= 0 {
		o.PongWait = d.PongWait
	}
	if o.SendRate <= 0 {
		o.SendRate = d.SendRate
	}
	if o.SendBurst <= 0 {
		o.SendBurst = d.SendBurst
	}
	if o.TypingInterval <= 0 {
		o.TypingInterval = d.TypingInterval
	}
	if o.ReadInterval <= 0 {
		o.ReadInterval = d.ReadInterval
	}
}

// Gateway serves the chatroom WebSocket endpoint.
type Gateway struct {
	svc      *app.Service
	hub      *Hub
	opts     Options
	upgrader websocket.Upgrader
}

// New builds a gateway and its hub.
func New(svc *app.Service, br broker.Broker, opts Options) *Gateway {
	opts.normalize()
	g := &Gateway{svc: svc, hub: NewHub(br), opts: opts}
	g.upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     g.checkOrigin,
	}
	return g
}

// Hub exposes the local subscription table to the HTTP API (online counts).
func (g *Gateway) Hub() *Hub { return g.hub }

// ServeWS upgrades and serves one connection. Authentication has already
// happened in the route middleware; identity.Actor reads the claims.
func (g *Gateway) ServeWS(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	ws, err := g.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	ctx := context.WithoutCancel(c.Request.Context())
	conn := newConn(ctx, g, g.hub, ws, core.NewID(), actor.ID, actor.Name, actor.IsAdmin)
	g.hub.Add(conn)
	go conn.writePump()
	go func() {
		defer g.disconnect(conn)
		conn.readPump()
	}()
}

func (g *Gateway) checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		// A non-browser client sends no Origin. Refusing it would break the
		// TUI and leave the browser as the only client the server can serve.
		return true
	}
	for _, allowed := range g.opts.AllowedOrigins {
		if allowed == "*" || allowed == origin {
			return true
		}
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	slog.Warn("chatroom: refused websocket origin", "origin", origin, "host", r.Host)
	return false
}

func (g *Gateway) disconnect(c *Conn) {
	c.close()
	for _, roomID := range g.hub.Remove(c) {
		g.hub.BroadcastSignal(roomID, wire.Signal{
			Kind:   wire.SignalPresenceDelta,
			RoomID: roomID,
			Payload: wire.PresenceDelta{
				MemberID: c.UserID,
				Status:   "offline",
			},
		}, nil)
	}
}

func (g *Gateway) handle(c *Conn, f wire.ClientFrame) {
	if f.V != 0 && f.V != wire.ProtocolVersion {
		c.sendError(f.ID, "unsupported_version", "this server speaks protocol 2", false)
		return
	}
	switch f.Type {
	case wire.TypeHello:
		g.handleHello(c, f)
	case wire.TypeJoin:
		g.handleJoin(c, f)
	case wire.TypeLeave:
		g.handleLeave(c, f)
	case wire.TypeSyncRequest:
		g.handleSync(c, f)
	case wire.TypeSend:
		g.handleSend(c, f)
	case wire.TypeEdit:
		g.handleEdit(c, f)
	case wire.TypeDelete:
		g.handleDelete(c, f)
	case wire.TypeReaction:
		g.handleReaction(c, f)
	case wire.TypeRead:
		g.handleRead(c, f)
	case wire.TypeTyping:
		g.handleTyping(c, f)
	case wire.TypeApprove:
		c.sendError(f.ID, "not_implemented", core.ErrNotImplemented.Error(), false)
	case wire.TypePing:
		g.handlePing(c, f)
	default:
		c.sendError(f.ID, "invalid_argument", "unknown frame type", false)
	}
}

func (g *Gateway) handleHello(c *Conn, f wire.ClientFrame) {
	var p wire.HelloPayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	if len(p.Rooms) > g.opts.MaxRoomsPerConn {
		c.sendError(f.ID, "limit_exceeded", "too many rooms in hello", false)
		return
	}

	type joinedRoom struct {
		roomID string
		result *app.JoinResult
	}
	joined := make([]joinedRoom, 0, len(p.Rooms))
	states := make([]wire.RoomState, 0, len(p.Rooms))

	for _, rc := range p.Rooms {
		if rc.RoomID == "" {
			continue
		}
		// Subscribe before reading the snapshot so events that commit during
		// the read are buffered rather than lost.
		if err := g.hub.Join(c, rc.RoomID); err != nil {
			states = append(states, wire.RoomState{RoomID: rc.RoomID, Error: "internal"})
			continue
		}
		res, err := g.svc.Join(c.ctx, actorOf(c), rc.RoomID, rc.AfterSeq, 0)
		if err != nil {
			g.hub.Leave(c, rc.RoomID)
			code, _ := codeOf(err)
			states = append(states, wire.RoomState{RoomID: rc.RoomID, Error: code})
			continue
		}
		g.hub.SetWatermark(rc.RoomID, res.HighWatermark)
		joined = append(joined, joinedRoom{roomID: rc.RoomID, result: res})
		states = append(states, wire.RoomState{RoomID: rc.RoomID, LastSeq: res.HighWatermark, Joined: true})
	}

	c.sendFrame(wire.ServerFrame{
		V:    wire.ProtocolVersion,
		Type: wire.TypeReady,
		ID:   f.ID,
		Payload: wire.ReadyPayload{
			Protocol:     wire.ProtocolVersion,
			HeartbeatSec: int(g.opts.Heartbeat.Seconds()),
			Rooms:        states,
			Limits:       g.limits(),
		},
	}, true)

	for _, room := range joined {
		g.deliverJoin(c, room.roomID, room.result)
	}
}

func (g *Gateway) handleJoin(c *Conn, f wire.ClientFrame) {
	var p wire.JoinPayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	if p.RoomID == "" {
		p.RoomID = f.RoomID
	}
	if p.RoomID == "" {
		c.sendError(f.ID, "invalid_argument", "room_id is required", false)
		return
	}
	if err := g.hub.Join(c, p.RoomID); err != nil {
		c.sendError(f.ID, "internal", err.Error(), true)
		return
	}
	res, err := g.svc.Join(c.ctx, actorOf(c), p.RoomID, p.AfterSeq, p.Tail)
	if err != nil {
		g.hub.Leave(c, p.RoomID)
		g.fail(c, f.ID, err)
		return
	}
	g.hub.SetWatermark(p.RoomID, res.HighWatermark)
	g.deliverJoin(c, p.RoomID, res)
}

func (g *Gateway) handleLeave(c *Conn, f wire.ClientFrame) {
	var p wire.LeavePayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	if p.RoomID == "" {
		p.RoomID = f.RoomID
	}
	g.hub.Leave(c, p.RoomID)
	// Another device of the same user may still be in the room.
	if !g.hub.UserOnline(p.RoomID, c.UserID) {
		g.hub.BroadcastSignal(p.RoomID, wire.Signal{
			Kind:    wire.SignalPresenceDelta,
			RoomID:  p.RoomID,
			Payload: wire.PresenceDelta{MemberID: c.UserID, Status: "offline"},
		}, nil)
	}
}

func (g *Gateway) handleSync(c *Conn, f wire.ClientFrame) {
	var p wire.SyncPayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	if p.RoomID == "" {
		p.RoomID = f.RoomID
	}
	if !g.requireJoined(c, f.ID, p.RoomID) {
		return
	}
	res, err := g.svc.Sync(c.ctx, actorOf(c), p.RoomID, p.AfterSeq, p.Limit)
	if err != nil {
		g.fail(c, f.ID, err)
		return
	}
	c.sendFrame(wire.ServerFrame{
		V:      wire.ProtocolVersion,
		Type:   wire.TypeSyncBatch,
		ID:     f.ID,
		RoomID: p.RoomID,
		Payload: wire.SyncBatchPayload{
			Events:        res.Events,
			NextSeq:       res.NextSeq,
			HighWatermark: res.HighWatermark,
			HasMore:       res.HasMore,
		},
	}, true)
}

func (g *Gateway) handleSend(c *Conn, f wire.ClientFrame) {
	if !c.sendLimiter.Allow() {
		c.sendError(f.ID, "rate_limited", "slow down", true)
		return
	}
	if !g.requireJoined(c, f.ID, f.RoomID) {
		return
	}
	var p wire.SendPayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	ev, err := g.svc.Send(c.ctx, actorOf(c), app.SendRequest{
		RoomID:        f.RoomID,
		ClientEventID: p.ClientEventID,
		ContentType:   p.ContentType,
		Content:       p.Content,
		Attachments:   p.Attachments,
		Mentions:      p.Mentions,
		ReplyTo:       p.ReplyTo,
	})
	if err != nil {
		g.fail(c, f.ID, err)
		return
	}
	g.ack(c, f, ev.RoomID, ev.Seq)
}

func (g *Gateway) handleEdit(c *Conn, f wire.ClientFrame) {
	if !c.sendLimiter.Allow() {
		c.sendError(f.ID, "rate_limited", "slow down", true)
		return
	}
	if !g.requireJoined(c, f.ID, f.RoomID) {
		return
	}
	var p wire.EditPayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	ev, err := g.svc.Edit(c.ctx, actorOf(c), app.EditRequest{
		RoomID: f.RoomID, MessageID: p.MessageID, Revision: p.Revision,
		Content: p.Content, Attachments: p.Attachments,
	})
	if err != nil {
		g.fail(c, f.ID, err)
		return
	}
	g.ack(c, f, ev.RoomID, ev.Seq)
}

func (g *Gateway) handleDelete(c *Conn, f wire.ClientFrame) {
	if !g.requireJoined(c, f.ID, f.RoomID) {
		return
	}
	var p wire.DeletePayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	ev, err := g.svc.Delete(c.ctx, actorOf(c), f.RoomID, p.MessageID, p.Revision)
	if err != nil {
		g.fail(c, f.ID, err)
		return
	}
	g.ack(c, f, ev.RoomID, ev.Seq)
}

func (g *Gateway) handleReaction(c *Conn, f wire.ClientFrame) {
	if !c.sendLimiter.Allow() {
		c.sendError(f.ID, "rate_limited", "slow down", true)
		return
	}
	if !g.requireJoined(c, f.ID, f.RoomID) {
		return
	}
	var p wire.ReactionSetPayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	ev, err := g.svc.React(c.ctx, actorOf(c), f.RoomID, p.MessageID, p.Emoji, p.On)
	if err != nil {
		g.fail(c, f.ID, err)
		return
	}
	g.ack(c, f, ev.RoomID, ev.Seq)
}

func (g *Gateway) handleRead(c *Conn, f wire.ClientFrame) {
	if !c.readLimiter.Allow() {
		return
	}
	if !g.requireJoined(c, f.ID, f.RoomID) {
		return
	}
	var p wire.ReadPayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	if err := g.svc.Read(c.ctx, actorOf(c), f.RoomID, p.Seq); err != nil {
		g.fail(c, f.ID, err)
	}
}

func (g *Gateway) handleTyping(c *Conn, f wire.ClientFrame) {
	if !c.typingLimiter.Allow() {
		return
	}
	if !g.requireJoined(c, f.ID, f.RoomID) {
		return
	}
	var p wire.TypingPayload
	if err := decode(f.Payload, &p); err != nil {
		c.sendError(f.ID, "invalid_argument", err.Error(), false)
		return
	}
	if err := g.svc.Typing(c.ctx, actorOf(c), f.RoomID, p.On); err != nil {
		g.fail(c, f.ID, err)
	}
}

func (g *Gateway) handlePing(c *Conn, f wire.ClientFrame) {
	c.sendFrame(wire.ServerFrame{
		V:       wire.ProtocolVersion,
		Type:    wire.TypePong,
		ID:      f.ID,
		Payload: wire.PongPayload{Watermarks: g.hub.Watermarks(c)},
	}, false)
}

func (g *Gateway) deliverJoin(c *Conn, roomID string, res *app.JoinResult) {
	if res.Snapshot {
		c.sendFrame(wire.ServerFrame{
			V:      wire.ProtocolVersion,
			Type:   wire.TypeSnapshot,
			RoomID: roomID,
			Payload: wire.SnapshotPayload{
				Reason:        "join",
				Room:          res.Room,
				Viewer:        res.Viewer,
				Members:       res.Members,
				Messages:      res.Messages,
				HighWatermark: res.HighWatermark,
				FromSeq:       res.HighWatermark,
			},
		}, true)
	} else {
		c.sendFrame(wire.ServerFrame{
			V:      wire.ProtocolVersion,
			Type:   wire.TypeSyncBatch,
			RoomID: roomID,
			Payload: wire.SyncBatchPayload{
				Events:        res.Events,
				NextSeq:       res.NextSeq,
				HighWatermark: res.HighWatermark,
				HasMore:       res.HasMore,
			},
		}, true)
	}
	g.hub.Activate(c, roomID, res.NextSeq-1)
	g.hub.BroadcastSignal(roomID, wire.Signal{
		Kind:    wire.SignalPresenceDelta,
		RoomID:  roomID,
		Payload: wire.PresenceDelta{MemberID: c.UserID, Status: "online"},
	}, c)
	c.sendFrame(wire.ServerFrame{
		V:      wire.ProtocolVersion,
		Type:   wire.TypeSignal,
		RoomID: roomID,
		Payload: wire.Signal{
			Kind:    wire.SignalPresenceSnapshot,
			RoomID:  roomID,
			Payload: wire.PresenceSnapshot{Members: g.hub.Online(roomID)},
		},
	}, false)
}

func (g *Gateway) requireJoined(c *Conn, id, roomID string) bool {
	if roomID == "" {
		c.sendError(id, "invalid_argument", "room_id is required", false)
		return false
	}
	if !g.hub.Joined(c, roomID) {
		c.sendError(id, "not_joined", "join the room before using it", false)
		return false
	}
	return true
}

func (g *Gateway) ack(c *Conn, f wire.ClientFrame, roomID string, seq int64) {
	c.sendFrame(wire.ServerFrame{
		V:       wire.ProtocolVersion,
		Type:    wire.TypeAck,
		ID:      f.ID,
		RoomID:  roomID,
		Payload: wire.AckPayload{Seq: seq},
	}, true)
}

func (g *Gateway) fail(c *Conn, id string, err error) {
	code, retryable := codeOf(err)
	c.sendError(id, code, err.Error(), retryable)
}

func (g *Gateway) limits() wire.Limits {
	return wire.Limits{
		MaxFrameBytes: g.opts.MaxFrameBytes,
		MaxTextBytes:  g.opts.MaxTextBytes,
		TypingTTLSec:  int((6 * time.Second).Seconds()),
	}
}

func actorOf(c *Conn) app.Actor {
	return app.Actor{ID: c.UserID, Name: c.UserName, Kind: core.MemberHuman, IsAdmin: c.IsAdmin}
}

func codeOf(err error) (code string, retryable bool) {
	switch {
	case err == nil:
		return "", false
	case errors.Is(err, core.ErrRoomNotFound), errors.Is(err, core.ErrMessageNotFound), errors.Is(err, core.ErrMemberNotFound):
		return "not_found", false
	case errors.Is(err, core.ErrNotMember):
		return "not_member", false
	case errors.Is(err, core.ErrForbidden):
		return "forbidden", false
	case errors.Is(err, core.ErrInvalidArgument):
		return "invalid_argument", false
	case errors.Is(err, core.ErrRevisionConflict):
		return "revision_conflict", false
	case errors.Is(err, core.ErrConflict):
		return "conflict", false
	case errors.Is(err, core.ErrLimitExceeded):
		return "limit_exceeded", false
	case errors.Is(err, core.ErrNotImplemented):
		return "not_implemented", false
	default:
		return "internal", true
	}
}

func decode[T any](raw json.RawMessage, out *T) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}
