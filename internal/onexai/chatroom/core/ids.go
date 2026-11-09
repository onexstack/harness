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

// Package core holds the chatroom's pure domain: its event types, the state
// they produce, and the reducer that applies them. It has no database, network
// or WebSocket dependency, so the server and the TUI apply exactly the same
// logic to exactly the same events.
package core

import "github.com/google/uuid"

// NewID returns a time-ordered UUIDv7. Ordering matters for the identifiers
// that become primary keys or are exposed to clients: a v7 identifier sorts by
// creation time, so inserts stay local in the index instead of scattering
// across the whole B-tree.
func NewID() string {
	id, err := uuid.NewV7()
	if err != nil {
		// NewV7 only fails when the system cannot produce randomness. Falling
		// back to a random v4 keeps the identifier unique even then; only the
		// time ordering, which is an index optimisation, is lost.
		return uuid.NewString()
	}
	return id.String()
}
