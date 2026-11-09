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

package core

import "errors"

// Domain errors. They are sentinels rather than typed errors so the gateway and
// the HTTP layer can map them to wire codes without importing the store.
var (
	ErrRoomNotFound     = errors.New("chatroom: room not found")
	ErrMessageNotFound  = errors.New("chatroom: message not found")
	ErrMemberNotFound   = errors.New("chatroom: member not found")
	ErrNotMember        = errors.New("chatroom: not a room member")
	ErrForbidden        = errors.New("chatroom: forbidden")
	ErrInvalidArgument  = errors.New("chatroom: invalid argument")
	ErrRevisionConflict = errors.New("chatroom: revision conflict")
	ErrConflict         = errors.New("chatroom: conflict")
	ErrLimitExceeded    = errors.New("chatroom: limit exceeded")
	ErrNotImplemented   = errors.New("chatroom: not implemented")
)
