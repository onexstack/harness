// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"sync"
	"time"
)

// EventKind separates the three things a supervisor has to say.
type EventKind string

const (
	// EventState is a process moving from one state to another.
	EventState EventKind = "state"
	// EventLog is a line of a process's output.
	EventLog EventKind = "log"
	// EventNote is something worth saying that is neither: a backoff that has
	// begun, a watch that fired, a dependency that was skipped.
	EventNote EventKind = "note"
)

// Event is one thing that happened.
type Event struct {
	Kind    EventKind
	Process string
	// From and To describe a State event. From is empty for the first one.
	From State
	To   State
	// Ready, Restarts and Exit carry the facts a state change does not:
	// a process can be Running and not ready, and it can be Running for the
	// fourth time.
	Ready    bool
	Restarts int
	Exit     string
	// Detail is the sentence to show beside the state: why it is restarting,
	// what it is waiting for.
	Detail string
	// Line is the output for a Log event.
	Line string
	// Truncated marks a Log event that carries no line because the process's
	// output was thrown away rather than extended: a reader showing what it has
	// been told needs to clear its own copy.
	Truncated bool
	At        time.Time
}

// Subscription is a reader's view of the event stream.
type Subscription struct {
	// C is the stream. It is never closed: a subscriber stops reading by
	// calling Close, which is the only thing that has to happen exactly once.
	C <-chan Event

	// Close stops the subscription. It is idempotent.
	Close func()

	// Dropped reports how many events this subscriber was too slow to receive.
	// A reader that never sees it can still be correct; a reader that cannot
	// find out that it missed a state change cannot.
	Dropped func() uint64
}

// bus fans events out to every subscriber.
//
// # Why a slow subscriber loses events rather than slowing the engine
//
// The supervisor is the thing that keeps services up; a terminal that cannot
// keep up with it is a viewer. If publishing waited for the slowest viewer,
// a paused TUI or a stalled HTTP client would stop the restarts — the tail
// would be wagging the dog. So the send is non-blocking, the count of what was
// lost is kept, and a reader that notices it fell behind can re-read the
// snapshot it is displaying.
type bus struct {
	mu   sync.Mutex
	next int
	subs map[int]*subscriber
}

type subscriber struct {
	ch      chan Event
	dropped uint64
	closed  bool
}

func newBus() *bus {
	return &bus{subs: map[int]*subscriber{}}
}

// subscribe registers a reader with a buffer of buf events.
func (b *bus) subscribe(buf int) *Subscription {
	if buf <= 0 {
		buf = 1
	}
	b.mu.Lock()
	id := b.next
	b.next++
	s := &subscriber{ch: make(chan Event, buf)}
	b.subs[id] = s
	b.mu.Unlock()

	var once sync.Once
	return &Subscription{
		C: s.ch,
		Close: func() {
			once.Do(func() {
				b.mu.Lock()
				delete(b.subs, id)
				s.closed = true
				b.mu.Unlock()
			})
		},
		Dropped: func() uint64 {
			b.mu.Lock()
			defer b.mu.Unlock()
			return s.dropped
		},
	}
}

// publish delivers ev to everyone, and never blocks.
func (b *bus) publish(ev Event) {
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.subs {
		select {
		case s.ch <- ev:
		default:
			s.dropped++
		}
	}
}
