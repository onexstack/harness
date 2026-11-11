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

// Package pg is the PostgreSQL implementation of the chatroom store. The
// schema is applied from migrations/0001_init.sql rather than AutoMigrate so
// the DDL is reviewable and the indexes are explicit.
package pg

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/onexstack/onexstack/pkg/ptr"
	"github.com/onexstack/onexstack/pkg/store/where"
	"gorm.io/gorm"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Store is the PostgreSQL-backed store.
type Store struct {
	db *gorm.DB
}

// New checks the dialect and returns a store. The chatroom deliberately
// requires PostgreSQL: it uses savepoints-free SELECT ... FOR UPDATE, jsonb and
// partial unique indexes, and a MySQL emulation of those would be a second
// implementation to keep correct.
func New(db *gorm.DB) (*Store, error) {
	if db == nil {
		return nil, errors.New("chatroom: nil database")
	}
	if db.Dialector.Name() != "postgres" {
		return nil, fmt.Errorf("chatroom: postgres is required, got %q", db.Dialector.Name())
	}
	return &Store{db: db}, nil
}

// Migrate applies the embedded DDL. Every statement is idempotent, so a restart
// is safe.
func (s *Store) Migrate(ctx context.Context) error {
	raw, err := migrationFS.ReadFile("migrations/0001_init.sql")
	if err != nil {
		return err
	}
	for _, stmt := range splitStatements(string(raw)) {
		if err := s.db.WithContext(ctx).Exec(stmt).Error; err != nil {
			return fmt.Errorf("chatroom: migrate: %w", err)
		}
	}
	return nil
}

// splitStatements removes full-line comments and splits on semicolons. The DDL
// uses no semicolons inside strings or bodies, which is why a parser is not
// needed here.
func splitStatements(sqlText string) []string {
	var b strings.Builder
	for _, line := range strings.Split(sqlText, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	parts := strings.Split(b.String(), ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// CreateRoom inserts a room, its sequence row and its initial members.
func (s *Store) CreateRoom(ctx context.Context, room core.Room, members []core.Member) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		aiPolicy := room.AIPolicy
		if len(aiPolicy) == 0 {
			aiPolicy = json.RawMessage(`{}`)
		}
		var clientRoomID *string
		if room.ClientRoomID != "" {
			clientRoomID = &room.ClientRoomID
		}
		if err := tx.Exec(
			`INSERT INTO chatroom.room
			 (room_id, client_room_id, name, topic, visibility, join_policy, owner_id, ai_policy, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			room.RoomID, clientRoomID, room.Name, room.Topic, room.Visibility,
			room.JoinPolicy, room.OwnerID, string(aiPolicy), room.CreatedAt, room.UpdatedAt,
		).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO chatroom.room_seq (room_id) VALUES (?)`, room.RoomID).Error; err != nil {
			return err
		}
		for _, m := range members {
			if err := tx.Exec(
				`INSERT INTO chatroom.room_member
				 (room_id, member_id, member_type, display_name, role, notify_level, joined_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)
				 ON CONFLICT (room_id, member_id) DO NOTHING`,
				room.RoomID, m.MemberID, m.MemberType, m.DisplayName, m.Role, m.NotifyLevel, m.JoinedAt,
			).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// GetRoom returns one room. The SQL lives on Rooms(); this keeps the
// domain-shaped method app.Service calls without a second implementation.
func (s *Store) GetRoom(ctx context.Context, roomID string) (*core.Room, error) {
	room, err := s.Rooms().Get(ctx, where.F("room_id", roomID))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, core.ErrRoomNotFound
	}
	return room, err
}

// GetRoomByClientID returns the room a retried create refers to.
func (s *Store) GetRoomByClientID(ctx context.Context, ownerID, clientRoomID string) (*core.Room, error) {
	return s.Rooms().GetByClientID(ctx, ownerID, clientRoomID)
}

// ListRooms returns the caller's rooms with unread counts.
func (s *Store) ListRooms(ctx context.Context, memberID string) ([]core.RoomSummary, error) {
	return s.Rooms().ListForMember(ctx, memberID)
}

// GetMember returns one member.
func (s *Store) GetMember(ctx context.Context, roomID, memberID string) (*core.Member, error) {
	member, err := s.Members().Get(ctx, where.F("room_id", roomID, "member_id", memberID))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, core.ErrMemberNotFound
	}
	return member, err
}

// ListMembers returns the roster.
func (s *Store) ListMembers(ctx context.Context, roomID string) ([]core.Member, error) {
	return s.Members().ListActive(ctx, roomID)
}

// AdvanceRead moves the read watermark forward.
func (s *Store) AdvanceRead(ctx context.Context, roomID, memberID string, seq int64) error {
	return s.Members().AdvanceRead(ctx, roomID, memberID, seq)
}

// LastSeq returns the committed high watermark.
func (s *Store) LastSeq(ctx context.Context, roomID string) (int64, error) {
	return s.RoomSeqs().LastSeq(ctx, roomID)
}

type roomRow struct {
	RoomID       string     `gorm:"column:room_id"`
	ClientRoomID *string    `gorm:"column:client_room_id"`
	Name         string     `gorm:"column:name"`
	Topic        string     `gorm:"column:topic"`
	Visibility   string     `gorm:"column:visibility"`
	JoinPolicy   string     `gorm:"column:join_policy"`
	OwnerID      string     `gorm:"column:owner_id"`
	AIPolicy     []byte     `gorm:"column:ai_policy"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
	ArchivedAt   *time.Time `gorm:"column:archived_at"`
}

func (r roomRow) toCore() core.Room {
	out := core.Room{
		RoomID:       r.RoomID,
		Name:         r.Name,
		Topic:        r.Topic,
		Visibility:   r.Visibility,
		JoinPolicy:   r.JoinPolicy,
		OwnerID:      r.OwnerID,
		AIPolicy:     r.AIPolicy,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
		ArchivedAt:   r.ArchivedAt,
		ClientRoomID: ptr.From(r.ClientRoomID),
	}
	return out
}

type memberRow struct {
	RoomID         string     `gorm:"column:room_id"`
	MemberID       string     `gorm:"column:member_id"`
	MemberType     string     `gorm:"column:member_type"`
	DisplayName    string     `gorm:"column:display_name"`
	Role           string     `gorm:"column:role"`
	NotifyLevel    string     `gorm:"column:notify_level"`
	LastReadSeq    int64      `gorm:"column:last_read_seq"`
	LastMentionSeq int64      `gorm:"column:last_mention_seq"`
	JoinedAt       time.Time  `gorm:"column:joined_at"`
	LeftAt         *time.Time `gorm:"column:left_at"`
	BannedAt       *time.Time `gorm:"column:banned_at"`
}

func (r memberRow) toCore() core.Member {
	return core.Member{
		RoomID:         r.RoomID,
		MemberID:       r.MemberID,
		MemberType:     r.MemberType,
		DisplayName:    r.DisplayName,
		Role:           r.Role,
		NotifyLevel:    r.NotifyLevel,
		LastReadSeq:    r.LastReadSeq,
		LastMentionSeq: r.LastMentionSeq,
		JoinedAt:       r.JoinedAt,
		LeftAt:         r.LeftAt,
		BannedAt:       r.BannedAt,
	}
}

// roomSummaryRow is flat on purpose. GORM's scan does not reliably populate a
// struct that embeds another struct, and an embedded roomRow silently produced
// summaries with an empty room id and name.
type roomSummaryRow struct {
	RoomID         string     `gorm:"column:room_id"`
	ClientRoomID   *string    `gorm:"column:client_room_id"`
	Name           string     `gorm:"column:name"`
	Topic          string     `gorm:"column:topic"`
	Visibility     string     `gorm:"column:visibility"`
	JoinPolicy     string     `gorm:"column:join_policy"`
	OwnerID        string     `gorm:"column:owner_id"`
	AIPolicy       []byte     `gorm:"column:ai_policy"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at"`
	ArchivedAt     *time.Time `gorm:"column:archived_at"`
	LastSeq        int64      `gorm:"column:last_seq"`
	LastMessageSeq int64      `gorm:"column:last_message_seq"`
	LastMessageAt  *time.Time `gorm:"column:last_message_at"`
	LastPreview    string     `gorm:"column:last_preview"`
	Unread         int64      `gorm:"column:unread"`
	MentionUnread  bool       `gorm:"column:mention_unread"`
}

func (r roomSummaryRow) toCore() core.RoomSummary {
	room := core.Room{
		RoomID:       r.RoomID,
		Name:         r.Name,
		Topic:        r.Topic,
		Visibility:   r.Visibility,
		JoinPolicy:   r.JoinPolicy,
		OwnerID:      r.OwnerID,
		AIPolicy:     r.AIPolicy,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
		ArchivedAt:   r.ArchivedAt,
		ClientRoomID: ptr.From(r.ClientRoomID),
	}
	return core.RoomSummary{
		Room:           room,
		LastSeq:        r.LastSeq,
		LastMessageSeq: r.LastMessageSeq,
		LastMessageAt:  r.LastMessageAt,
		LastPreview:    r.LastPreview,
		Unread:         r.Unread,
		MentionUnread:  r.MentionUnread,
	}
}
