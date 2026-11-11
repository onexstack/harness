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

package pg

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"time"

	"github.com/onexstack/onexstack/pkg/store/where"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	chatstore "code.feizaonet.com/ai/harness/internal/harness/chatroom/store"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// The per-table stores below give every chatroom table the standard onexstack
// shape (Create/Update/Delete/Get/List over where.Options) while the domain
// operations stay on the aggregate. The SQL is PostgreSQL-specific on purpose:
// the schema is uuid/jsonb and created by a migration, not AutoMigrate.

const (
	roomCols = `room_id::text AS room_id, client_room_id, name, topic, visibility,
	            join_policy, owner_id, ai_policy, created_at, updated_at, archived_at`

	memberCols = `room_id::text AS room_id, member_id, member_type, display_name, role,
	              notify_level, last_read_seq, last_mention_seq, joined_at, left_at, banned_at`

	seqCols = `room_id::text AS room_id, last_seq, last_message_seq, last_message_at, last_preview`
)

// Rooms returns the standard CRUD surface for chatroom.room.
func (s *Store) Rooms() chatstore.RoomStore { return &roomStore{s} }

// RoomSeqs returns the standard CRUD surface for chatroom.room_seq.
func (s *Store) RoomSeqs() chatstore.RoomSeqStore { return &roomSeqStore{s} }

// Members returns the standard CRUD surface for chatroom.room_member.
func (s *Store) Members() chatstore.MemberStore { return &memberStore{s} }

type roomStore struct{ s *Store }

var _ chatstore.RoomStore = (*roomStore)(nil)

func (r *roomStore) Create(ctx context.Context, obj *core.Room) error {
	now := time.Now().UTC()
	if obj.CreatedAt.IsZero() {
		obj.CreatedAt = now
	}
	if obj.UpdatedAt.IsZero() {
		obj.UpdatedAt = now
	}
	aiPolicy := obj.AIPolicy
	if len(aiPolicy) == 0 {
		aiPolicy = json.RawMessage(`{}`)
	}
	var clientRoomID any
	if obj.ClientRoomID != "" {
		clientRoomID = obj.ClientRoomID
	}
	return r.s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(
			`INSERT INTO chatroom.room
			 (room_id, client_room_id, name, topic, visibility, join_policy, owner_id,
			  ai_policy, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			obj.RoomID, clientRoomID, obj.Name, obj.Topic, obj.Visibility,
			obj.JoinPolicy, obj.OwnerID, string(aiPolicy), obj.CreatedAt, obj.UpdatedAt,
		).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO chatroom.room_seq (room_id) VALUES (?)`, obj.RoomID).Error
	})
}

func (r *roomStore) Update(ctx context.Context, obj *core.Room) error {
	var clientRoomID any
	if obj.ClientRoomID != "" {
		clientRoomID = obj.ClientRoomID
	}
	aiPolicy := obj.AIPolicy
	if len(aiPolicy) == 0 {
		aiPolicy = json.RawMessage(`{}`)
	}
	updatedAt := obj.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	return r.s.db.WithContext(ctx).Exec(
		`UPDATE chatroom.room
		    SET client_room_id = ?, name = ?, topic = ?, visibility = ?, join_policy = ?,
		        owner_id = ?, ai_policy = ?, updated_at = ?, archived_at = ?
		  WHERE room_id = ?`,
		clientRoomID, obj.Name, obj.Topic, obj.Visibility, obj.JoinPolicy,
		obj.OwnerID, string(aiPolicy), updatedAt, obj.ArchivedAt, obj.RoomID,
	).Error
}

// Delete removes the matching rooms and their child rows. The schema has no
// foreign keys, so a bare room delete would leave members, events, messages and
// reactions behind as unreachable orphans; the in-memory store already cascades,
// and an admin surface should not have to know the difference.
func (r *roomStore) Delete(ctx context.Context, opts *where.Options) error {
	_, rooms, err := r.List(ctx, opts)
	if err != nil {
		return err
	}
	return r.s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, room := range rooms {
			for _, stmt := range []string{
				`DELETE FROM chatroom.room_reaction WHERE room_id = ?`,
				`DELETE FROM chatroom.room_message WHERE room_id = ?`,
				`DELETE FROM chatroom.room_event WHERE room_id = ?`,
				`DELETE FROM chatroom.room_member WHERE room_id = ?`,
				`DELETE FROM chatroom.room_seq WHERE room_id = ?`,
				`DELETE FROM chatroom.room_ai_run WHERE room_id = ?`,
				`DELETE FROM chatroom.room WHERE room_id = ?`,
			} {
				if err := tx.Exec(stmt, room.RoomID).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *roomStore) Get(ctx context.Context, opts *where.Options) (*core.Room, error) {
	var row roomRow
	db := applyOpts(r.s.db.WithContext(ctx).Table("chatroom.room").Select(roomCols), opts)
	if err := db.Take(&row).Error; err != nil {
		return nil, err
	}
	room := row.toCore()
	return &room, nil
}

func (r *roomStore) List(ctx context.Context, opts *where.Options) (int64, []*core.Room, error) {
	total, err := countRows(r.s.db.WithContext(ctx).Table("chatroom.room"), opts)
	if err != nil {
		return 0, nil, err
	}
	var rows []roomRow
	db := applyOpts(r.s.db.WithContext(ctx).Table("chatroom.room").Select(roomCols), opts)
	if err := db.Order("created_at DESC").Find(&rows).Error; err != nil {
		return 0, nil, err
	}
	out := make([]*core.Room, 0, len(rows))
	for i := range rows {
		room := rows[i].toCore()
		out = append(out, &room)
	}
	return total, out, nil
}

func (r *roomStore) CreateWithMembers(ctx context.Context, room core.Room, members []core.Member) error {
	return r.s.CreateRoom(ctx, room, members)
}

func (r *roomStore) GetByClientID(ctx context.Context, ownerID, clientRoomID string) (*core.Room, error) {
	var row roomRow
	res := r.s.db.WithContext(ctx).Raw(
		`SELECT room_id::text AS room_id, client_room_id, name, topic, visibility, join_policy,
		        owner_id, ai_policy, created_at, updated_at, archived_at
		   FROM chatroom.room WHERE owner_id = ? AND client_room_id = ?`,
		ownerID, clientRoomID).Scan(&row)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, core.ErrRoomNotFound
	}
	room := row.toCore()
	return &room, nil
}

func (r *roomStore) ListForMember(ctx context.Context, memberID string) ([]core.RoomSummary, error) {
	var rows []roomSummaryRow
	err := r.s.db.WithContext(ctx).Raw(
		`SELECT r.room_id::text AS room_id, r.name, r.topic, r.visibility, r.join_policy,
		        r.owner_id, r.ai_policy, r.created_at, r.updated_at, r.archived_at,
		        COALESCE(s.last_seq, 0) AS last_seq,
		        COALESCE(s.last_message_seq, 0) AS last_message_seq,
		        s.last_message_at, COALESCE(s.last_preview, '') AS last_preview,
		        (SELECT COUNT(*) FROM chatroom.room_message msg
		          WHERE msg.room_id = r.room_id
		            AND msg.seq > m.last_read_seq
		            AND msg.sender_id <> m.member_id
		            AND msg.deleted_at IS NULL) AS unread,
		        (m.last_mention_seq > m.last_read_seq) AS mention_unread
		   FROM chatroom.room_member m
		   JOIN chatroom.room r ON r.room_id = m.room_id
		   LEFT JOIN chatroom.room_seq s ON s.room_id = r.room_id
		  WHERE m.member_id = ? AND m.left_at IS NULL AND m.banned_at IS NULL
		    AND r.archived_at IS NULL
		  ORDER BY COALESCE(s.last_message_at, r.created_at) DESC`, memberID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]core.RoomSummary, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toCore())
	}
	return out, nil
}

type roomSeqStore struct{ s *Store }

var _ chatstore.RoomSeqStore = (*roomSeqStore)(nil)

func (q *roomSeqStore) Create(ctx context.Context, obj *chatstore.RoomSeq) error {
	return q.s.db.WithContext(ctx).Exec(
		`INSERT INTO chatroom.room_seq
		 (room_id, last_seq, last_message_seq, last_message_at, last_preview)
		 VALUES (?, ?, ?, ?, ?)`,
		obj.RoomID, obj.LastSeq, obj.LastMessageSeq, obj.LastMessageAt, obj.LastPreview,
	).Error
}

func (q *roomSeqStore) Update(ctx context.Context, obj *chatstore.RoomSeq) error {
	return q.s.db.WithContext(ctx).Exec(
		`UPDATE chatroom.room_seq
		    SET last_seq = ?, last_message_seq = ?, last_message_at = ?, last_preview = ?
		  WHERE room_id = ?`,
		obj.LastSeq, obj.LastMessageSeq, obj.LastMessageAt, obj.LastPreview, obj.RoomID,
	).Error
}

func (q *roomSeqStore) Delete(ctx context.Context, opts *where.Options) error {
	db := applyOpts(q.s.db.WithContext(ctx).Table("chatroom.room_seq"), opts)
	return db.Delete(&roomSeqRow{}).Error
}

func (q *roomSeqStore) Get(ctx context.Context, opts *where.Options) (*chatstore.RoomSeq, error) {
	var row roomSeqRow
	db := applyOpts(q.s.db.WithContext(ctx).Table("chatroom.room_seq").Select(seqCols), opts)
	if err := db.Take(&row).Error; err != nil {
		return nil, err
	}
	seq := row.toCore()
	return &seq, nil
}

func (q *roomSeqStore) List(
	ctx context.Context, opts *where.Options,
) (int64, []*chatstore.RoomSeq, error) {
	total, err := countRows(q.s.db.WithContext(ctx).Table("chatroom.room_seq"), opts)
	if err != nil {
		return 0, nil, err
	}
	var rows []roomSeqRow
	db := applyOpts(q.s.db.WithContext(ctx).Table("chatroom.room_seq").Select(seqCols), opts)
	if err := db.Order("room_id").Find(&rows).Error; err != nil {
		return 0, nil, err
	}
	out := make([]*chatstore.RoomSeq, 0, len(rows))
	for i := range rows {
		seq := rows[i].toCore()
		out = append(out, &seq)
	}
	return total, out, nil
}

func (q *roomSeqStore) LastSeq(ctx context.Context, roomID string) (int64, error) {
	var seq int64
	err := q.s.db.WithContext(ctx).Raw(
		`SELECT last_seq FROM chatroom.room_seq WHERE room_id = ?`, roomID).Row().Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, core.ErrRoomNotFound
	}
	return seq, err
}

type memberStore struct{ s *Store }

var _ chatstore.MemberStore = (*memberStore)(nil)

func (m *memberStore) Create(ctx context.Context, obj *core.Member) error {
	joinedAt := obj.JoinedAt
	if joinedAt.IsZero() {
		joinedAt = time.Now().UTC()
	}
	return m.s.db.WithContext(ctx).Exec(
		`INSERT INTO chatroom.room_member
		 (room_id, member_id, member_type, display_name, role, notify_level,
		  last_read_seq, last_mention_seq, joined_at, left_at, banned_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (room_id, member_id) DO NOTHING`,
		obj.RoomID, obj.MemberID, obj.MemberType, obj.DisplayName, obj.Role,
		obj.NotifyLevel, obj.LastReadSeq, obj.LastMentionSeq, joinedAt, obj.LeftAt, obj.BannedAt,
	).Error
}

func (m *memberStore) Update(ctx context.Context, obj *core.Member) error {
	return m.s.db.WithContext(ctx).Exec(
		`UPDATE chatroom.room_member
		    SET member_type = ?, display_name = ?, role = ?, notify_level = ?,
		        last_read_seq = ?, last_mention_seq = ?, left_at = ?, banned_at = ?
		  WHERE room_id = ? AND member_id = ?`,
		obj.MemberType, obj.DisplayName, obj.Role, obj.NotifyLevel,
		obj.LastReadSeq, obj.LastMentionSeq, obj.LeftAt, obj.BannedAt,
		obj.RoomID, obj.MemberID,
	).Error
}

func (m *memberStore) Delete(ctx context.Context, opts *where.Options) error {
	db := applyOpts(m.s.db.WithContext(ctx).Table("chatroom.room_member"), opts)
	return db.Delete(&memberRow{}).Error
}

func (m *memberStore) Get(ctx context.Context, opts *where.Options) (*core.Member, error) {
	var row memberRow
	db := applyOpts(m.s.db.WithContext(ctx).Table("chatroom.room_member").Select(memberCols), opts)
	if err := db.Take(&row).Error; err != nil {
		return nil, err
	}
	member := row.toCore()
	return &member, nil
}

func (m *memberStore) List(
	ctx context.Context, opts *where.Options,
) (int64, []*core.Member, error) {
	total, err := countRows(m.s.db.WithContext(ctx).Table("chatroom.room_member"), opts)
	if err != nil {
		return 0, nil, err
	}
	var rows []memberRow
	db := applyOpts(m.s.db.WithContext(ctx).Table("chatroom.room_member").Select(memberCols), opts)
	if err := db.Order("joined_at ASC").Find(&rows).Error; err != nil {
		return 0, nil, err
	}
	out := make([]*core.Member, 0, len(rows))
	for i := range rows {
		member := rows[i].toCore()
		out = append(out, &member)
	}
	return total, out, nil
}

func (m *memberStore) ListActive(ctx context.Context, roomID string) ([]core.Member, error) {
	var rows []memberRow
	err := m.s.db.WithContext(ctx).Raw(
		`SELECT room_id::text AS room_id, member_id, member_type, display_name, role, notify_level,
		        last_read_seq, last_mention_seq, joined_at, left_at, banned_at
		   FROM chatroom.room_member WHERE room_id = ? AND left_at IS NULL AND banned_at IS NULL
		  ORDER BY joined_at ASC`, roomID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]core.Member, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toCore())
	}
	return out, nil
}

func (m *memberStore) AdvanceRead(ctx context.Context, roomID, memberID string, seq int64) error {
	res := m.s.db.WithContext(ctx).Exec(
		`UPDATE chatroom.room_member SET last_read_seq = GREATEST(last_read_seq, ?)
		  WHERE room_id = ? AND member_id = ?`, seq, roomID, memberID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return core.ErrMemberNotFound
	}
	return nil
}

// applyOpts applies every part of opts (predicates plus paging) to db.
func applyOpts(db *gorm.DB, opts *where.Options) *gorm.DB {
	if opts == nil {
		return db
	}
	return opts.Where(db)
}

// countRows counts the rows matching opts' predicates, ignoring its paging.
func countRows(db *gorm.DB, opts *where.Options) (int64, error) {
	var total int64
	if opts != nil {
		// Options.Where appends built conditions to Clauses when Queries is
		// non-empty, so the count needs its own copy.
		cp := where.Options{
			Filters: maps.Clone(opts.Filters),
			Queries: append([]where.Query(nil), opts.Queries...),
			Clauses: append([]clause.Expression(nil), opts.Clauses...),
			Limit:   -1,
		}
		db = cp.Where(db)
	}
	if err := db.Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

type roomSeqRow struct {
	RoomID         string     `gorm:"column:room_id"`
	LastSeq        int64      `gorm:"column:last_seq"`
	LastMessageSeq int64      `gorm:"column:last_message_seq"`
	LastMessageAt  *time.Time `gorm:"column:last_message_at"`
	LastPreview    string     `gorm:"column:last_preview"`
}

func (r roomSeqRow) toCore() chatstore.RoomSeq {
	return chatstore.RoomSeq{
		RoomID:         r.RoomID,
		LastSeq:        r.LastSeq,
		LastMessageSeq: r.LastMessageSeq,
		LastMessageAt:  r.LastMessageAt,
		LastPreview:    r.LastPreview,
	}
}
