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

// Package chatroom is a self-contained real-time chat bounded context. It does
// not reuse the legacy conversation model: a room has its own identity, its own
// append-only log and its own sequence, and the WebSocket protocol is built
// around that log rather than around platform message ids.
package chatroom

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
	"gorm.io/gorm"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/app"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/broker"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/gateway"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/httpapi"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/store/pg"
)

// Options are the chatroom's runtime bounds.
type Options struct {
	Enabled         bool
	Migrate         bool
	SyncLimit       int
	HistoryLimit    int
	MaxMembers      int
	MaxTextBytes    int
	DefaultTail     int
	TypingTTL       time.Duration
	Heartbeat       time.Duration
	MaxFrameBytes   int64
	MaxRoomsPerConn int
	AllowedOrigins  []string
	SendRate        float64
	SendBurst       int
}

// DefaultOptions returns the local-deployment defaults.
func DefaultOptions() Options {
	return Options{
		Enabled:         true,
		Migrate:         true,
		SyncLimit:       200,
		HistoryLimit:    200,
		MaxMembers:      500,
		MaxTextBytes:    32 << 10,
		DefaultTail:     50,
		TypingTTL:       6 * time.Second,
		Heartbeat:       30 * time.Second,
		MaxFrameBytes:   512 << 10,
		MaxRoomsPerConn: 100,
		SendRate:        20,
		SendBurst:       40,
	}
}

// Chatroom owns the service, the local broker and the gateway.
type Chatroom struct {
	store  app.Store
	broker *broker.Memory
	svc    *app.Service
	gw     *gateway.Gateway
	http   *httpapi.Handler
	opts   Options
}

// New builds the chatroom over an existing GORM connection.
//
// A non-PostgreSQL deployment is left without a chatroom rather than failing
// startup: the rest of the chat server still has to serve Lark, and a feature
// that needs PostgreSQL should not take the process down on a MySQL host.
func New(ctx context.Context, db *gorm.DB, opts Options) (*Chatroom, error) {
	if !opts.Enabled {
		return nil, nil
	}
	if db == nil || db.Dialector.Name() != "postgres" {
		dialect := "<nil>"
		if db != nil {
			dialect = db.Dialector.Name()
		}
		slog.Warn("chatroom disabled: PostgreSQL is required", "dialect", dialect)
		return nil, nil
	}
	store, err := pg.New(db)
	if err != nil {
		return nil, err
	}
	if opts.Migrate {
		if err := store.Migrate(ctx); err != nil {
			return nil, err
		}
	}
	return NewWithStore(store, opts), nil
}

// NewWithStore builds a chatroom over any Store. It exists so the application
// and gateway can be exercised without a database.
func NewWithStore(store app.Store, opts Options) *Chatroom {
	br := broker.NewMemory()
	svc := app.New(store, br, app.Options{
		SyncLimit:    opts.SyncLimit,
		HistoryLimit: opts.HistoryLimit,
		MaxMembers:   opts.MaxMembers,
		MaxTextBytes: opts.MaxTextBytes,
		TypingTTL:    opts.TypingTTL,
		DefaultTail:  opts.DefaultTail,
	})
	gw := gateway.New(svc, br, gateway.Options{
		MaxFrameBytes:   opts.MaxFrameBytes,
		MaxTextBytes:    opts.MaxTextBytes,
		MaxRoomsPerConn: opts.MaxRoomsPerConn,
		Heartbeat:       opts.Heartbeat,
		AllowedOrigins:  opts.AllowedOrigins,
		SendRate:        rateLimit(opts.SendRate),
		SendBurst:       opts.SendBurst,
	})
	return &Chatroom{
		store:  store,
		broker: br,
		svc:    svc,
		gw:     gw,
		http:   httpapi.New(svc, gw.Hub()),
		opts:   opts,
	}
}

// Register mounts the WebSocket and REST routes on an authenticated group.
func (c *Chatroom) Register(rg *gin.RouterGroup) {
	if c == nil {
		return
	}
	rg.GET("/ws", c.gw.ServeWS)
	c.http.Register(rg)
}

// Close stops the broker. Open connections close on their own when the HTTP
// server shuts down; a committed event is never lost because the database, not
// the broker, is the source of truth.
func (c *Chatroom) Close() error {
	if c == nil || c.broker == nil {
		return nil
	}
	return c.broker.Close()
}

// Service exposes the application service for tests and for the agent bridge.
func (c *Chatroom) Service() *app.Service { return c.svc }

// Gateway exposes the transport for tests.
func (c *Chatroom) Gateway() *gateway.Gateway { return c.gw }

func rateLimit(v float64) rate.Limit {
	if v <= 0 {
		v = DefaultOptions().SendRate
	}
	return rate.Limit(v)
}
