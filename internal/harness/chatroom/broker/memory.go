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

package broker

import (
	"context"
	"sync"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/wire"
)

// Memory is the single-process broker. It has no external dependency and is the
// default for a local deployment.
type Memory struct {
	mu      sync.RWMutex
	closed  bool
	nextID  uint64
	events  map[string]map[uint64]func(core.Event)
	signals map[string]map[uint64]func(wire.Signal)
}

// NewMemory returns an empty in-process broker.
func NewMemory() *Memory {
	return &Memory{
		events:  make(map[string]map[uint64]func(core.Event)),
		signals: make(map[string]map[uint64]func(wire.Signal)),
	}
}

// Publish delivers one event to every current subscriber of its room.
func (b *Memory) Publish(_ context.Context, ev core.Event) error {
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return ErrClosed
	}
	fns := make([]func(core.Event), 0, len(b.events[ev.RoomID]))
	for _, fn := range b.events[ev.RoomID] {
		fns = append(fns, fn)
	}
	b.mu.RUnlock()

	for _, fn := range fns {
		fn(ev)
	}
	return nil
}

// Subscribe registers fn for a room's durable events.
func (b *Memory) Subscribe(_ context.Context, roomID string, fn func(core.Event)) (func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, ErrClosed
	}
	b.nextID++
	id := b.nextID
	if b.events[roomID] == nil {
		b.events[roomID] = make(map[uint64]func(core.Event))
	}
	b.events[roomID][id] = fn
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.events[roomID], id)
		if len(b.events[roomID]) == 0 {
			delete(b.events, roomID)
		}
	}, nil
}

// PublishSignal delivers one ephemeral signal to a room's subscribers.
func (b *Memory) PublishSignal(_ context.Context, sig wire.Signal) error {
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return ErrClosed
	}
	fns := make([]func(wire.Signal), 0, len(b.signals[sig.RoomID]))
	for _, fn := range b.signals[sig.RoomID] {
		fns = append(fns, fn)
	}
	b.mu.RUnlock()

	for _, fn := range fns {
		fn(sig)
	}
	return nil
}

// SubscribeSignals registers fn for a room's ephemeral signals.
func (b *Memory) SubscribeSignals(_ context.Context, roomID string, fn func(wire.Signal)) (func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, ErrClosed
	}
	b.nextID++
	id := b.nextID
	if b.signals[roomID] == nil {
		b.signals[roomID] = make(map[uint64]func(wire.Signal))
	}
	b.signals[roomID][id] = fn
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.signals[roomID], id)
		if len(b.signals[roomID]) == 0 {
			delete(b.signals, roomID)
		}
	}, nil
}

// Close stops accepting new work. Subscribers are dropped; a gateway that is
// still running will fail its next publish and recover through sync.
func (b *Memory) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	b.events = make(map[string]map[uint64]func(core.Event))
	b.signals = make(map[string]map[uint64]func(wire.Signal))
	return nil
}
