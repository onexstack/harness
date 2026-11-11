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

// Package chatroomtest mounts an in-memory chatroom behind bearer auth.
//
// It exists for external clients of the chatroom protocol, such as the private
// harness CLI, which need to exercise their client against the real server
// without depending on the server's internal packages. The API is deliberately
// small and unstable: it exposes only a handler and a token minter, never an
// internal chatroom type.
package chatroomtest

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/store/memory"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/auth/bearer"
)

// DefaultSecret is used when Options.Secret is empty.
const DefaultSecret = "chatroomtest-secret"

// Options configure the test server.
type Options struct {
	// Secret signs and verifies the bearer tokens minted by Token.
	Secret string
}

// Server is an in-memory chatroom served behind bearer authentication.
type Server struct {
	engine *gin.Engine
	secret string
}

// New builds a test server. It sets gin to test mode so the caller does not
// have to.
func New(opts Options) *Server {
	secret := opts.Secret
	if secret == "" {
		secret = DefaultSecret
	}

	gin.SetMode(gin.TestMode)
	cr := chatroom.NewWithStore(memory.New(), chatroom.DefaultOptions())
	engine := gin.New()
	cr.Register(engine.Group("/v2", bearer.AuthWithMode(secret, false, "")))

	return &Server{engine: engine, secret: secret}
}

// Handler returns the HTTP handler to mount on an httptest.Server.
func (s *Server) Handler() http.Handler { return s.engine }

// Secret returns the secret used to sign tokens.
func (s *Server) Secret() string { return s.secret }

// Token mints an HS256 bearer token for userID.
func (s *Server) Token(userID, name string) (string, error) {
	if userID == "" {
		return "", errors.New("chatroomtest: userID is required")
	}
	claims := bearer.Claims{UserID: userID, Name: name}
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(time.Hour))
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.secret))
}
