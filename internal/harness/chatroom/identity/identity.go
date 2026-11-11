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

// Package identity maps an authenticated HTTP request to the chatroom actor.
// It is the only place that knows which JWT claim becomes the member id, so the
// WebSocket and the REST surface cannot disagree about who is calling.
package identity

import (
	"github.com/gin-gonic/gin"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/app"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/auth/bearer"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// Actor returns the caller. The user id is the member id; the display name is
// the name the login provider reported, falling back to the id.
func Actor(c *gin.Context) (app.Actor, bool) {
	claims, ok := bearer.ClaimsFrom(c)
	if !ok || claims == nil {
		return app.Actor{}, false
	}
	id := claims.UserID
	if id == "" {
		id = claims.OpenID
	}
	if id == "" {
		return app.Actor{}, false
	}
	name := claims.Name
	if name == "" {
		name = id
	}
	return app.Actor{
		ID:      id,
		Name:    name,
		Kind:    core.MemberHuman,
		IsAdmin: claims.IsAdmin,
	}, true
}
