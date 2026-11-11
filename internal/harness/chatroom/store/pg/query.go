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
	"encoding/json"
	"strings"
	"time"

	"github.com/onexstack/onexstack/pkg/ptr"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// ListEventsAfter returns durable events in sequence order, bounded by the
// watermark the caller read before its snapshot.
func (s *Store) ListEventsAfter(ctx context.Context, roomID string, afterSeq, highWatermark int64, limit int) ([]core.Event, error) {
	return s.Events().ListAfter(ctx, roomID, afterSeq, highWatermark, limit)
}

// ListMessagesBefore returns up to limit messages before a sequence, oldest
// first. It reads the read model, not the event log: the caller wants the
// current revision, not the history of how it got there.
func (s *Store) ListMessagesBefore(ctx context.Context, roomID string, beforeSeq, highWatermark int64, limit int) ([]core.Message, error) {
	return s.Messages().ListBefore(ctx, roomID, beforeSeq, highWatermark, limit)
}

// GetMessage returns one message's current revision.
func (s *Store) GetMessage(ctx context.Context, roomID, messageID string) (*core.Message, error) {
	return s.Messages().GetByID(ctx, roomID, messageID)
}

// SearchMessages finds messages by substring, newest first. ILIKE without an
// extra index is deliberate for v1: a pg_trgm index needs a superuser-created
// extension, and a migration that fails on a locked-down database is worse than
// a scan over one room's messages.
func (s *Store) SearchMessages(ctx context.Context, roomID, query string, limit int) ([]core.Message, error) {
	return s.Messages().Search(ctx, roomID, query, limit)
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

type messageRow struct {
	RoomID      string     `gorm:"column:room_id"`
	Seq         int64      `gorm:"column:seq"`
	MessageID   string     `gorm:"column:message_id"`
	SenderID    string     `gorm:"column:sender_id"`
	SenderType  string     `gorm:"column:sender_type"`
	SenderName  string     `gorm:"column:sender_name"`
	ContentType string     `gorm:"column:content_type"`
	Content     string     `gorm:"column:content"`
	Attachments []byte     `gorm:"column:attachments"`
	Mentions    []byte     `gorm:"column:mentions"`
	ReplyTo     *string    `gorm:"column:reply_to"`
	Revision    int        `gorm:"column:revision"`
	AIRunID     *string    `gorm:"column:ai_run_id"`
	EditedAt    *time.Time `gorm:"column:edited_at"`
	DeletedAt   *time.Time `gorm:"column:deleted_at"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
}

func (r messageRow) toCore() core.Message {
	message := core.Message{
		RoomID:      r.RoomID,
		Seq:         r.Seq,
		MessageID:   r.MessageID,
		SenderID:    r.SenderID,
		SenderType:  r.SenderType,
		SenderName:  r.SenderName,
		ContentType: r.ContentType,
		Content:     r.Content,
		Revision:    r.Revision,
		EditedAt:    r.EditedAt,
		DeletedAt:   r.DeletedAt,
		CreatedAt:   r.CreatedAt,
	}
	if len(r.Attachments) > 0 {
		_ = json.Unmarshal(r.Attachments, &message.Attachments)
	}
	if len(r.Mentions) > 0 {
		_ = json.Unmarshal(r.Mentions, &message.Mentions)
	}
	message.ReplyTo = ptr.From(r.ReplyTo)
	message.AIRunID = ptr.From(r.AIRunID)
	return message
}
