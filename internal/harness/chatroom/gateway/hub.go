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

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/broker"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/wire"
)

// maxJoinBuffer bounds the events held for a connection that is still reading
// its snapshot. Beyond it the connection is marked for a gap, which its next
// sync repairs; the alternative is an unbounded buffer per joining client.
const maxJoinBuffer = 1024

type bufferedEvent struct {
	seq int64
	raw []byte
}

type subscription struct {
	active bool
	buffer []bufferedEvent
}

// Hub owns the process's connections and their room subscriptions. It is the
// only place that knows which local clients are watching a room.
type Hub struct {
	mu         sync.RWMutex
	rooms      map[string]map[*Conn]*subscription
	eventsStop map[string]func()
	signalStop map[string]func()
	watermark  map[string]int64
	broker     broker.Broker
}

// NewHub returns a hub over the given broker.
func NewHub(br broker.Broker) *Hub {
	return &Hub{
		rooms:      make(map[string]map[*Conn]*subscription),
		eventsStop: make(map[string]func()),
		signalStop: make(map[string]func()),
		watermark:  make(map[string]int64),
		broker:     br,
	}
}

// Add registers a connection.
func (h *Hub) Add(c *Conn) {
	h.mu.Lock()
	c.rooms = make(map[string]struct{})
	h.mu.Unlock()
}

// Join subscribes a connection to a room. The first local subscriber creates
// the broker subscriptions; live events are buffered until Activate.
func (h *Hub) Join(c *Conn, roomID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := c.rooms[roomID]; ok {
		return nil
	}
	if h.rooms[roomID] == nil {
		h.rooms[roomID] = make(map[*Conn]*subscription)
	}
	first := len(h.rooms[roomID]) == 0
	h.rooms[roomID][c] = &subscription{}
	c.rooms[roomID] = struct{}{}

	if first {
		stop, err := h.broker.Subscribe(context.Background(), roomID, func(ev core.Event) { h.deliverEvent(roomID, ev) })
		if err != nil {
			delete(h.rooms[roomID], c)
			delete(c.rooms, roomID)
			return err
		}
		h.eventsStop[roomID] = stop
		sigStop, err := h.broker.SubscribeSignals(context.Background(), roomID, func(sig wire.Signal) { h.deliverSignal(roomID, sig) })
		if err != nil {
			stop()
			delete(h.eventsStop, roomID)
			delete(h.rooms[roomID], c)
			delete(c.rooms, roomID)
			return err
		}
		h.signalStop[roomID] = sigStop
	}
	return nil
}

// Activate flushes the events buffered while the connection was reading its
// snapshot. Events at or below fromSeq are already represented by that
// snapshot and are dropped.
func (h *Hub) Activate(c *Conn, roomID string, fromSeq int64) {
	h.mu.Lock()
	sub := h.rooms[roomID][c]
	if sub == nil {
		h.mu.Unlock()
		return
	}
	sub.active = true
	buffered := sub.buffer
	sub.buffer = nil
	h.mu.Unlock()

	for _, b := range buffered {
		if b.seq > fromSeq {
			c.enqueue(b.raw, true)
		}
	}
}

// Leave removes a connection from a room. The room's broker subscriptions are
// cancelled when its last local subscriber leaves.
func (h *Hub) Leave(c *Conn, roomID string) {
	h.mu.Lock()
	var stop, sigStop func()
	if subs, ok := h.rooms[roomID]; ok {
		delete(subs, c)
		if len(subs) == 0 {
			delete(h.rooms, roomID)
			stop = h.eventsStop[roomID]
			sigStop = h.signalStop[roomID]
			delete(h.eventsStop, roomID)
			delete(h.signalStop, roomID)
		}
	}
	delete(c.rooms, roomID)
	h.mu.Unlock()

	if stop != nil {
		stop()
	}
	if sigStop != nil {
		sigStop()
	}
}

// Remove drops a connection from every room and reports which rooms the user
// left entirely, so the gateway can broadcast an offline presence delta.
func (h *Hub) Remove(c *Conn) []string {
	h.mu.Lock()
	var stops []func()
	left := make([]string, 0, len(c.rooms))
	for roomID := range c.rooms {
		subs := h.rooms[roomID]
		if subs != nil {
			delete(subs, c)
			if len(subs) == 0 {
				delete(h.rooms, roomID)
				if stop := h.eventsStop[roomID]; stop != nil {
					stops = append(stops, stop)
				}
				if stop := h.signalStop[roomID]; stop != nil {
					stops = append(stops, stop)
				}
				delete(h.eventsStop, roomID)
				delete(h.signalStop, roomID)
			}
		}
		if !h.userOnlineLocked(roomID, c.UserID) {
			left = append(left, roomID)
		}
	}
	c.rooms = make(map[string]struct{})
	h.mu.Unlock()

	for _, stop := range stops {
		stop()
	}
	return left
}

// Joined reports whether the connection is subscribed to a room.
func (h *Hub) Joined(c *Conn, roomID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.rooms[roomID][c] != nil
}

// UserOnline reports whether any connection of the user is still in the room.
func (h *Hub) UserOnline(roomID, userID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.userOnlineLocked(roomID, userID)
}

// SetWatermark records the DB watermark observed when a connection joined.
func (h *Hub) SetWatermark(roomID string, seq int64) {
	h.mu.Lock()
	if seq > h.watermark[roomID] {
		h.watermark[roomID] = seq
	}
	h.mu.Unlock()
}

// Watermarks returns the highest sequence this instance has seen for each room
// the connection is in.
func (h *Hub) Watermarks(c *Conn) map[string]int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make(map[string]int64, len(c.rooms))
	for roomID := range c.rooms {
		out[roomID] = h.watermark[roomID]
	}
	return out
}

// Online returns the distinct human/agent ids currently connected to a room.
func (h *Hub) Online(roomID string) []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	seen := make(map[string]struct{}, len(h.rooms[roomID]))
	out := make([]string, 0, len(h.rooms[roomID]))
	for c := range h.rooms[roomID] {
		if _, ok := seen[c.UserID]; ok {
			continue
		}
		seen[c.UserID] = struct{}{}
		out = append(out, c.UserID)
	}
	return out
}

// BroadcastSignal sends an ephemeral signal to a room, optionally skipping one
// connection (the originator of a typing or read event).
func (h *Hub) BroadcastSignal(roomID string, sig wire.Signal, except *Conn) {
	raw, err := json.Marshal(wire.ServerFrame{V: wire.ProtocolVersion, Type: wire.TypeSignal, RoomID: roomID, Payload: sig})
	if err != nil {
		return
	}
	h.mu.RLock()
	conns := make([]*Conn, 0, len(h.rooms[roomID]))
	for c, sub := range h.rooms[roomID] {
		if c == except || !sub.active {
			continue
		}
		conns = append(conns, c)
	}
	h.mu.RUnlock()
	for _, c := range conns {
		c.enqueue(raw, false)
	}
}

func (h *Hub) deliverEvent(roomID string, ev core.Event) {
	raw, err := json.Marshal(wire.ServerFrame{V: wire.ProtocolVersion, Type: wire.TypeEvent, RoomID: roomID, Payload: ev})
	if err != nil {
		slog.Warn("chatroom: marshal event frame", "room_id", roomID, "seq", ev.Seq, "error", err)
		return
	}

	h.mu.Lock()
	if ev.Seq > h.watermark[roomID] {
		h.watermark[roomID] = ev.Seq
	}
	active := make([]*Conn, 0, len(h.rooms[roomID]))
	for c, sub := range h.rooms[roomID] {
		if sub.active {
			active = append(active, c)
			continue
		}
		if len(sub.buffer) >= maxJoinBuffer {
			// Dropping is safe: the client sees a sequence gap and syncs.
			slog.Warn("chatroom: join buffer full; client will resync", "room_id", roomID, "client_id", c.ID)
			continue
		}
		sub.buffer = append(sub.buffer, bufferedEvent{seq: ev.Seq, raw: raw})
	}
	h.mu.Unlock()

	for _, c := range active {
		c.enqueue(raw, true)
	}
}

func (h *Hub) deliverSignal(roomID string, sig wire.Signal) {
	raw, err := json.Marshal(wire.ServerFrame{V: wire.ProtocolVersion, Type: wire.TypeSignal, RoomID: roomID, Payload: sig})
	if err != nil {
		return
	}
	h.mu.RLock()
	conns := make([]*Conn, 0, len(h.rooms[roomID]))
	for c, sub := range h.rooms[roomID] {
		if sub.active {
			conns = append(conns, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range conns {
		c.enqueue(raw, false)
	}
}

func (h *Hub) userOnlineLocked(roomID, userID string) bool {
	for c := range h.rooms[roomID] {
		if c.UserID == userID {
			return true
		}
	}
	return false
}
