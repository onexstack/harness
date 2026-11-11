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

// Package broker moves committed events from the writer to the gateways that
// have local subscribers. It is at-most-once by design: a lost frame is
// recovered from the database with room.sync(after_seq), never from the broker.
package broker

import (
	"context"
	"errors"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/wire"
)

// ErrClosed is returned by a broker that has been shut down.
var ErrClosed = errors.New("chatroom: broker closed")

// Broker distributes durable events and ephemeral signals for one room.
//
// Subscribers must return quickly: Publish calls them in the publisher's
// goroutine to preserve per-room order. A gateway subscriber enqueues into a
// bounded connection buffer and never blocks on a client.
type Broker interface {
	Publish(ctx context.Context, ev core.Event) error
	Subscribe(ctx context.Context, roomID string, fn func(core.Event)) (cancel func(), err error)
	PublishSignal(ctx context.Context, sig wire.Signal) error
	SubscribeSignals(ctx context.Context, roomID string, fn func(wire.Signal)) (cancel func(), err error)
	Close() error
}
