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
	"strings"
	"time"

	"github.com/onexstack/onexstack/pkg/ptr"
	"gorm.io/gorm"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// Append writes one event and its read-model changes in a single transaction.
//
// The room's sequence row is locked FOR UPDATE. The lock is held until commit,
// so the order in which sequence numbers are allocated is the order in which
// they become visible. That is the property the sync cursor depends on: without
// it a reader can advance past a lower sequence that commits later and lose
// that event forever.
func (s *Store) Append(ctx context.Context, cmd core.AppendCommand) (*core.Event, error) {
	var result core.Event
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var lastSeq int64
		if err := tx.Raw(
			`SELECT last_seq FROM chatroom.room_seq WHERE room_id = ? FOR UPDATE`, cmd.RoomID,
		).Row().Scan(&lastSeq); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return core.ErrRoomNotFound
			}
			return err
		}

		// The idempotency check runs under the room lock, so two retries of the
		// same command cannot both miss it. A duplicate returns the original
		// sequence and consumes no new one.
		if cmd.ClientEventID != "" {
			var existing eventRow
			res := tx.Raw(
				`SELECT room_id::text AS room_id, seq, type, actor_id, client_event_id, payload, created_at
				   FROM chatroom.room_event
				  WHERE room_id = ? AND actor_id = ? AND client_event_id = ?`,
				cmd.RoomID, cmd.ActorID, cmd.ClientEventID).Scan(&existing)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				result = existing.toCore()
				return nil
			}
		}

		payload, err := json.Marshal(cmd.Payload)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		seq := lastSeq + 1
		if err := tx.Exec(
			`INSERT INTO chatroom.room_event
			 (room_id, seq, type, actor_id, client_event_id, payload, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			cmd.RoomID, seq, string(cmd.Type), cmd.ActorID, nullable(cmd.ClientEventID), string(payload), now,
		).Error; err != nil {
			return err
		}
		if err := applyReadModel(tx, cmd, seq, now); err != nil {
			return err
		}
		if err := tx.Exec(
			`UPDATE chatroom.room_seq SET last_seq = ? WHERE room_id = ?`, seq, cmd.RoomID,
		).Error; err != nil {
			return err
		}

		result = core.Event{
			RoomID:        cmd.RoomID,
			Seq:           seq,
			Type:          cmd.Type,
			ActorID:       cmd.ActorID,
			ClientEventID: cmd.ClientEventID,
			Payload:       payload,
			CreatedAt:     now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func applyReadModel(tx *gorm.DB, cmd core.AppendCommand, seq int64, now time.Time) error {
	switch p := cmd.Payload.(type) {
	case core.MessageCreatedPayload:
		attachments, err := jsonArray(p.Attachments)
		if err != nil {
			return err
		}
		mentions, err := jsonArray(p.Mentions)
		if err != nil {
			return err
		}
		if err := tx.Exec(
			`INSERT INTO chatroom.room_message
			 (room_id, seq, message_id, sender_id, sender_type, sender_name, content_type, content,
			  attachments, mentions, reply_to, revision, ai_run_id, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			cmd.RoomID, seq, p.MessageID, p.SenderID, p.SenderType, p.SenderName,
			p.ContentType, p.Content, string(attachments), string(mentions),
			nullable(p.ReplyTo), nullable(p.AIRunID), now,
		).Error; err != nil {
			return err
		}
		if err := tx.Exec(
			`UPDATE chatroom.room_seq
			    SET last_message_seq = ?, last_message_at = ?, last_preview = ?
			  WHERE room_id = ?`,
			seq, now, truncate(p.Content, 160), cmd.RoomID,
		).Error; err != nil {
			return err
		}
		if len(p.Mentions) > 0 {
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(p.Mentions)), ",")
			args := make([]any, 0, len(p.Mentions)+2)
			args = append(args, seq, cmd.RoomID)
			for _, mention := range p.Mentions {
				args = append(args, mention)
			}
			if err := tx.Exec(
				`UPDATE chatroom.room_member
				    SET last_mention_seq = GREATEST(last_mention_seq, ?)
				  WHERE room_id = ? AND member_id IN (`+placeholders+`)`, args...,
			).Error; err != nil {
				return err
			}
		}
	case core.MessageEditedPayload:
		attachments, err := jsonArray(p.Attachments)
		if err != nil {
			return err
		}
		return tx.Exec(
			`UPDATE chatroom.room_message
			    SET content = ?, attachments = ?, revision = ?, edited_at = ?
			  WHERE room_id = ? AND message_id = ?`,
			p.Content, string(attachments), p.Revision, p.EditedAt, cmd.RoomID, p.MessageID,
		).Error
	case core.MessageDeletedPayload:
		return tx.Exec(
			`UPDATE chatroom.room_message
			    SET content = '', attachments = '[]'::jsonb, revision = ?, deleted_at = ?
			  WHERE room_id = ? AND message_id = ?`,
			p.Revision, p.DeletedAt, cmd.RoomID, p.MessageID,
		).Error
	case core.ReactionPayload:
		if p.On {
			return tx.Exec(
				`INSERT INTO chatroom.room_reaction (room_id, message_id, member_id, emoji, created_at)
				 VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
				cmd.RoomID, p.MessageID, cmd.ActorID, p.Emoji, now,
			).Error
		}
		return tx.Exec(
			`DELETE FROM chatroom.room_reaction
			  WHERE room_id = ? AND message_id = ? AND member_id = ? AND emoji = ?`,
			cmd.RoomID, p.MessageID, cmd.ActorID, p.Emoji,
		).Error
	case core.MemberPayload:
		role := p.Role
		if role == "" {
			role = core.RoleMember
		}
		notify := p.NotifyLevel
		if notify == "" {
			notify = core.NotifyAll
		}
		memberType := p.MemberType
		if memberType == "" {
			memberType = core.MemberHuman
		}
		display := p.DisplayName
		if display == "" {
			display = p.MemberID
		}
		switch cmd.Type {
		case core.EventMemberJoined:
			return tx.Exec(
				`INSERT INTO chatroom.room_member
				 (room_id, member_id, member_type, display_name, role, notify_level, joined_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)
				 ON CONFLICT (room_id, member_id) DO UPDATE
				    SET member_type = EXCLUDED.member_type,
				        display_name = EXCLUDED.display_name,
				        role = EXCLUDED.role,
				        notify_level = EXCLUDED.notify_level,
				        left_at = NULL,
				        banned_at = NULL`,
				cmd.RoomID, p.MemberID, memberType, display, role, notify, now,
			).Error
		case core.EventMemberLeft:
			var banned *time.Time
			if p.Banned {
				banned = &now
			}
			return tx.Exec(
				`UPDATE chatroom.room_member SET left_at = ?, banned_at = COALESCE(?, banned_at)
				  WHERE room_id = ? AND member_id = ?`,
				now, banned, cmd.RoomID, p.MemberID,
			).Error
		case core.EventMemberUpdated:
			return tx.Exec(
				`UPDATE chatroom.room_member
				    SET role = ?, display_name = ?, notify_level = ?
				  WHERE room_id = ? AND member_id = ?`,
				role, display, notify, cmd.RoomID, p.MemberID,
			).Error
		}
	case core.RoomUpdatedPayload:
		updates := map[string]any{"updated_at": now}
		if p.Name != nil {
			updates["name"] = *p.Name
		}
		if p.Topic != nil {
			updates["topic"] = *p.Topic
		}
		if p.JoinPolicy != nil {
			updates["join_policy"] = *p.JoinPolicy
		}
		if len(p.AIPolicy) > 0 {
			updates["ai_policy"] = string(p.AIPolicy)
		}
		return tx.Table("chatroom.room").Where("room_id = ?", cmd.RoomID).Updates(updates).Error
	}
	return nil
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func jsonArray(v any) ([]byte, error) {
	if v == nil {
		return []byte("[]"), nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if string(b) == "null" {
		return []byte("[]"), nil
	}
	return b, nil
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// eventRow is the scan target for room_event. UUID columns are cast to text in
// the SELECT so a driver that returns [16]byte cannot break the mapping.
type eventRow struct {
	RoomID        string    `gorm:"column:room_id"`
	Seq           int64     `gorm:"column:seq"`
	Type          string    `gorm:"column:type"`
	ActorID       string    `gorm:"column:actor_id"`
	ClientEventID *string   `gorm:"column:client_event_id"`
	Payload       []byte    `gorm:"column:payload"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (r eventRow) toCore() core.Event {
	ev := core.Event{
		RoomID:        r.RoomID,
		Seq:           r.Seq,
		Type:          core.EventType(r.Type),
		ActorID:       r.ActorID,
		Payload:       r.Payload,
		CreatedAt:     r.CreatedAt,
		ClientEventID: ptr.From(r.ClientEventID),
	}
	return ev
}
