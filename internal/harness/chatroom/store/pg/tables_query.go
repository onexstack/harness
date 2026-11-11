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
	"time"

	"github.com/onexstack/onexstack/pkg/store/where"

	chatstore "code.feizaonet.com/ai/harness/internal/harness/chatroom/store"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

const (
	eventCols = `room_id::text AS room_id, seq, type, actor_id, client_event_id,
	             payload, created_at`

	messageCols = `room_id::text AS room_id, seq, message_id::text AS message_id,
	               sender_id, sender_type, sender_name, content_type, content,
	               attachments, mentions, reply_to::text AS reply_to, revision,
	               ai_run_id::text AS ai_run_id, edited_at, deleted_at, created_at`

	reactionCols = `room_id::text AS room_id, message_id::text AS message_id,
	                member_id, emoji, created_at`

	aiRunCols = `run_id::text AS run_id, room_id::text AS room_id, trigger_seq,
	             trigger_message_id::text AS trigger_message_id, agent_name,
	             stream_id::text AS stream_id, status, owner_instance, pending,
	             error, started_at, ended_at`
)

// Events returns the standard CRUD surface for chatroom.room_event.
func (s *Store) Events() chatstore.EventStore { return &eventStore{s} }

// Messages returns the standard CRUD surface for chatroom.room_message.
func (s *Store) Messages() chatstore.MessageStore { return &messageStore{s} }

// Reactions returns the standard CRUD surface for chatroom.room_reaction.
func (s *Store) Reactions() chatstore.ReactionStore { return &reactionStore{s} }

// AIRuns returns the standard CRUD surface for chatroom.room_ai_run.
func (s *Store) AIRuns() chatstore.AIRunStore { return &aiRunStore{s} }

type eventStore struct{ s *Store }

var _ chatstore.EventStore = (*eventStore)(nil)

func (e *eventStore) Create(ctx context.Context, obj *core.Event) error {
	createdAt := obj.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	var clientEventID any
	if obj.ClientEventID != "" {
		clientEventID = obj.ClientEventID
	}
	payload := obj.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	return e.s.db.WithContext(ctx).Exec(
		`INSERT INTO chatroom.room_event
		 (room_id, seq, type, actor_id, client_event_id, payload, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		obj.RoomID, obj.Seq, string(obj.Type), obj.ActorID, clientEventID,
		string(payload), createdAt,
	).Error
}

func (e *eventStore) Update(ctx context.Context, obj *core.Event) error {
	var clientEventID any
	if obj.ClientEventID != "" {
		clientEventID = obj.ClientEventID
	}
	payload := obj.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	return e.s.db.WithContext(ctx).Exec(
		`UPDATE chatroom.room_event
		    SET type = ?, actor_id = ?, client_event_id = ?, payload = ?
		  WHERE room_id = ? AND seq = ?`,
		string(obj.Type), obj.ActorID, clientEventID, string(payload), obj.RoomID, obj.Seq,
	).Error
}

func (e *eventStore) Delete(ctx context.Context, opts *where.Options) error {
	db := applyOpts(e.s.db.WithContext(ctx).Table("chatroom.room_event"), opts)
	return db.Delete(&eventRow{}).Error
}

func (e *eventStore) Get(ctx context.Context, opts *where.Options) (*core.Event, error) {
	var row eventRow
	db := applyOpts(e.s.db.WithContext(ctx).Table("chatroom.room_event").Select(eventCols), opts)
	if err := db.Take(&row).Error; err != nil {
		return nil, err
	}
	ev := row.toCore()
	return &ev, nil
}

func (e *eventStore) List(ctx context.Context, opts *where.Options) (int64, []*core.Event, error) {
	total, err := countRows(e.s.db.WithContext(ctx).Table("chatroom.room_event"), opts)
	if err != nil {
		return 0, nil, err
	}
	var rows []eventRow
	db := applyOpts(e.s.db.WithContext(ctx).Table("chatroom.room_event").Select(eventCols), opts)
	if err := db.Order("room_id, seq ASC").Find(&rows).Error; err != nil {
		return 0, nil, err
	}
	out := make([]*core.Event, 0, len(rows))
	for i := range rows {
		ev := rows[i].toCore()
		out = append(out, &ev)
	}
	return total, out, nil
}

func (e *eventStore) Append(ctx context.Context, cmd core.AppendCommand) (*core.Event, error) {
	return e.s.Append(ctx, cmd)
}

func (e *eventStore) ListAfter(
	ctx context.Context, roomID string, afterSeq, highWatermark int64, limit int,
) ([]core.Event, error) {
	if limit <= 0 {
		return nil, nil
	}
	var rows []eventRow
	err := e.s.db.WithContext(ctx).Raw(
		`SELECT room_id::text AS room_id, seq, type, actor_id, client_event_id, payload, created_at
		   FROM chatroom.room_event
		  WHERE room_id = ? AND seq > ? AND seq <= ?
		  ORDER BY seq ASC
		  LIMIT ?`, roomID, afterSeq, highWatermark, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]core.Event, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toCore())
	}
	return out, nil
}

type messageStore struct{ s *Store }

var _ chatstore.MessageStore = (*messageStore)(nil)

func (m *messageStore) Create(ctx context.Context, obj *core.Message) error {
	createdAt := obj.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	var replyTo, aiRunID any
	if obj.ReplyTo != "" {
		replyTo = obj.ReplyTo
	}
	if obj.AIRunID != "" {
		aiRunID = obj.AIRunID
	}
	attachments, err := json.Marshal(obj.Attachments)
	if err != nil {
		return err
	}
	mentions, err := json.Marshal(obj.Mentions)
	if err != nil {
		return err
	}
	return m.s.db.WithContext(ctx).Exec(
		`INSERT INTO chatroom.room_message
		 (room_id, seq, message_id, sender_id, sender_type, sender_name, content_type,
		  content, attachments, mentions, reply_to, revision, ai_run_id, edited_at,
		  deleted_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		obj.RoomID, obj.Seq, obj.MessageID, obj.SenderID, obj.SenderType, obj.SenderName,
		obj.ContentType, obj.Content, string(attachments), string(mentions), replyTo,
		obj.Revision, aiRunID, obj.EditedAt, obj.DeletedAt, createdAt,
	).Error
}

func (m *messageStore) Update(ctx context.Context, obj *core.Message) error {
	var replyTo, aiRunID any
	if obj.ReplyTo != "" {
		replyTo = obj.ReplyTo
	}
	if obj.AIRunID != "" {
		aiRunID = obj.AIRunID
	}
	attachments, err := json.Marshal(obj.Attachments)
	if err != nil {
		return err
	}
	mentions, err := json.Marshal(obj.Mentions)
	if err != nil {
		return err
	}
	return m.s.db.WithContext(ctx).Exec(
		`UPDATE chatroom.room_message
		    SET sender_id = ?, sender_type = ?, sender_name = ?, content_type = ?,
		        content = ?, attachments = ?, mentions = ?, reply_to = ?, revision = ?,
		        ai_run_id = ?, edited_at = ?, deleted_at = ?
		  WHERE room_id = ? AND seq = ?`,
		obj.SenderID, obj.SenderType, obj.SenderName, obj.ContentType, obj.Content,
		string(attachments), string(mentions), replyTo, obj.Revision, aiRunID,
		obj.EditedAt, obj.DeletedAt, obj.RoomID, obj.Seq,
	).Error
}

func (m *messageStore) Delete(ctx context.Context, opts *where.Options) error {
	db := applyOpts(m.s.db.WithContext(ctx).Table("chatroom.room_message"), opts)
	return db.Delete(&messageRow{}).Error
}

func (m *messageStore) Get(ctx context.Context, opts *where.Options) (*core.Message, error) {
	var row messageRow
	db := applyOpts(m.s.db.WithContext(ctx).Table("chatroom.room_message").Select(messageCols), opts)
	if err := db.Take(&row).Error; err != nil {
		return nil, err
	}
	message := row.toCore()
	return &message, nil
}

func (m *messageStore) List(
	ctx context.Context, opts *where.Options,
) (int64, []*core.Message, error) {
	total, err := countRows(m.s.db.WithContext(ctx).Table("chatroom.room_message"), opts)
	if err != nil {
		return 0, nil, err
	}
	var rows []messageRow
	db := applyOpts(m.s.db.WithContext(ctx).Table("chatroom.room_message").Select(messageCols), opts)
	if err := db.Order("room_id, seq ASC").Find(&rows).Error; err != nil {
		return 0, nil, err
	}
	out := make([]*core.Message, 0, len(rows))
	for i := range rows {
		message := rows[i].toCore()
		out = append(out, &message)
	}
	return total, out, nil
}

func (m *messageStore) ListBefore(
	ctx context.Context, roomID string, beforeSeq, highWatermark int64, limit int,
) ([]core.Message, error) {
	if limit <= 0 {
		return nil, nil
	}
	var rows []messageRow
	err := m.s.db.WithContext(ctx).Raw(
		`SELECT room_id::text AS room_id, seq, message_id::text AS message_id,
		        sender_id, sender_type, sender_name, content_type, content,
		        attachments, mentions, reply_to::text AS reply_to, revision,
		        ai_run_id::text AS ai_run_id, edited_at, deleted_at, created_at
		   FROM chatroom.room_message
		  WHERE room_id = ? AND seq < ? AND seq <= ?
		  ORDER BY seq DESC
		  LIMIT ?`, roomID, beforeSeq, highWatermark, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]core.Message, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		out = append(out, rows[i].toCore())
	}
	return out, nil
}

func (m *messageStore) Search(ctx context.Context, roomID, query string, limit int) ([]core.Message, error) {
	if limit <= 0 {
		return nil, nil
	}
	pattern := "%" + escapeLike(query) + "%"
	var rows []messageRow
	err := m.s.db.WithContext(ctx).Raw(
		`SELECT room_id::text AS room_id, seq, message_id::text AS message_id,
		        sender_id, sender_type, sender_name, content_type, content,
		        attachments, mentions, reply_to::text AS reply_to, revision,
		        ai_run_id::text AS ai_run_id, edited_at, deleted_at, created_at
		   FROM chatroom.room_message
		  WHERE room_id = ? AND deleted_at IS NULL AND content ILIKE ? ESCAPE '\'
		  ORDER BY seq DESC
		  LIMIT ?`, roomID, pattern, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]core.Message, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toCore())
	}
	return out, nil
}

func (m *messageStore) GetByID(ctx context.Context, roomID, messageID string) (*core.Message, error) {
	var row messageRow
	res := m.s.db.WithContext(ctx).Raw(
		`SELECT room_id::text AS room_id, seq, message_id::text AS message_id,
		        sender_id, sender_type, sender_name, content_type, content,
		        attachments, mentions, reply_to::text AS reply_to, revision,
		        ai_run_id::text AS ai_run_id, edited_at, deleted_at, created_at
		   FROM chatroom.room_message
		  WHERE room_id = ? AND message_id = ?`, roomID, messageID).Scan(&row)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, core.ErrMessageNotFound
	}
	message := row.toCore()
	return &message, nil
}

type reactionStore struct{ s *Store }

var _ chatstore.ReactionStore = (*reactionStore)(nil)

func (r *reactionStore) Create(ctx context.Context, obj *chatstore.Reaction) error {
	createdAt := obj.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	return r.s.db.WithContext(ctx).Exec(
		`INSERT INTO chatroom.room_reaction (room_id, message_id, member_id, emoji, created_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (message_id, member_id, emoji) DO NOTHING`,
		obj.RoomID, obj.MessageID, obj.MemberID, obj.Emoji, createdAt,
	).Error
}

func (r *reactionStore) Update(ctx context.Context, obj *chatstore.Reaction) error {
	return r.s.db.WithContext(ctx).Exec(
		`UPDATE chatroom.room_reaction SET created_at = ?
		  WHERE message_id = ? AND member_id = ? AND emoji = ?`,
		obj.CreatedAt, obj.MessageID, obj.MemberID, obj.Emoji,
	).Error
}

func (r *reactionStore) Delete(ctx context.Context, opts *where.Options) error {
	db := applyOpts(r.s.db.WithContext(ctx).Table("chatroom.room_reaction"), opts)
	return db.Delete(&reactionRow{}).Error
}

func (r *reactionStore) Get(ctx context.Context, opts *where.Options) (*chatstore.Reaction, error) {
	var row reactionRow
	db := applyOpts(r.s.db.WithContext(ctx).Table("chatroom.room_reaction").Select(reactionCols), opts)
	if err := db.Take(&row).Error; err != nil {
		return nil, err
	}
	reaction := row.toCore()
	return &reaction, nil
}

func (r *reactionStore) List(
	ctx context.Context, opts *where.Options,
) (int64, []*chatstore.Reaction, error) {
	total, err := countRows(r.s.db.WithContext(ctx).Table("chatroom.room_reaction"), opts)
	if err != nil {
		return 0, nil, err
	}
	var rows []reactionRow
	db := applyOpts(r.s.db.WithContext(ctx).Table("chatroom.room_reaction").Select(reactionCols), opts)
	if err := db.Order("created_at ASC").Find(&rows).Error; err != nil {
		return 0, nil, err
	}
	out := make([]*chatstore.Reaction, 0, len(rows))
	for i := range rows {
		reaction := rows[i].toCore()
		out = append(out, &reaction)
	}
	return total, out, nil
}

type aiRunStore struct{ s *Store }

var _ chatstore.AIRunStore = (*aiRunStore)(nil)

func (a *aiRunStore) Create(ctx context.Context, obj *chatstore.AIRun) error {
	return a.s.db.WithContext(ctx).Exec(
		`INSERT INTO chatroom.room_ai_run
		 (run_id, room_id, trigger_seq, trigger_message_id, agent_name, stream_id,
		  status, owner_instance, pending, error, started_at, ended_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		obj.RunID, obj.RoomID, obj.TriggerSeq, obj.TriggerMessageID, obj.AgentName,
		obj.StreamID, obj.Status, obj.OwnerInstance, nullableJSON(obj.Pending),
		nullableString(obj.Error), obj.StartedAt, obj.EndedAt,
	).Error
}

func (a *aiRunStore) Update(ctx context.Context, obj *chatstore.AIRun) error {
	return a.s.db.WithContext(ctx).Exec(
		`UPDATE chatroom.room_ai_run
		    SET status = ?, owner_instance = ?, pending = ?, error = ?,
		        started_at = ?, ended_at = ?
		  WHERE run_id = ?`,
		obj.Status, obj.OwnerInstance, nullableJSON(obj.Pending),
		nullableString(obj.Error), obj.StartedAt, obj.EndedAt, obj.RunID,
	).Error
}

func (a *aiRunStore) Delete(ctx context.Context, opts *where.Options) error {
	db := applyOpts(a.s.db.WithContext(ctx).Table("chatroom.room_ai_run"), opts)
	return db.Delete(&aiRunRow{}).Error
}

func (a *aiRunStore) Get(ctx context.Context, opts *where.Options) (*chatstore.AIRun, error) {
	var row aiRunRow
	db := applyOpts(a.s.db.WithContext(ctx).Table("chatroom.room_ai_run").Select(aiRunCols), opts)
	if err := db.Take(&row).Error; err != nil {
		return nil, err
	}
	run := row.toCore()
	return &run, nil
}

func (a *aiRunStore) List(
	ctx context.Context, opts *where.Options,
) (int64, []*chatstore.AIRun, error) {
	total, err := countRows(a.s.db.WithContext(ctx).Table("chatroom.room_ai_run"), opts)
	if err != nil {
		return 0, nil, err
	}
	var rows []aiRunRow
	db := applyOpts(a.s.db.WithContext(ctx).Table("chatroom.room_ai_run").Select(aiRunCols), opts)
	if err := db.Order("trigger_seq ASC").Find(&rows).Error; err != nil {
		return 0, nil, err
	}
	out := make([]*chatstore.AIRun, 0, len(rows))
	for i := range rows {
		run := rows[i].toCore()
		out = append(out, &run)
	}
	return total, out, nil
}

type reactionRow struct {
	RoomID    string    `gorm:"column:room_id"`
	MessageID string    `gorm:"column:message_id"`
	MemberID  string    `gorm:"column:member_id"`
	Emoji     string    `gorm:"column:emoji"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (r reactionRow) toCore() chatstore.Reaction {
	return chatstore.Reaction{
		RoomID:    r.RoomID,
		MessageID: r.MessageID,
		MemberID:  r.MemberID,
		Emoji:     r.Emoji,
		CreatedAt: r.CreatedAt,
	}
}

type aiRunRow struct {
	RunID            string     `gorm:"column:run_id"`
	RoomID           string     `gorm:"column:room_id"`
	TriggerSeq       int64      `gorm:"column:trigger_seq"`
	TriggerMessageID string     `gorm:"column:trigger_message_id"`
	AgentName        string     `gorm:"column:agent_name"`
	StreamID         string     `gorm:"column:stream_id"`
	Status           string     `gorm:"column:status"`
	OwnerInstance    string     `gorm:"column:owner_instance"`
	Pending          []byte     `gorm:"column:pending"`
	Error            *string    `gorm:"column:error"`
	StartedAt        *time.Time `gorm:"column:started_at"`
	EndedAt          *time.Time `gorm:"column:ended_at"`
}

func (r aiRunRow) toCore() chatstore.AIRun {
	run := chatstore.AIRun{
		RunID:            r.RunID,
		RoomID:           r.RoomID,
		TriggerSeq:       r.TriggerSeq,
		TriggerMessageID: r.TriggerMessageID,
		AgentName:        r.AgentName,
		StreamID:         r.StreamID,
		Status:           r.Status,
		OwnerInstance:    r.OwnerInstance,
		Pending:          r.Pending,
		StartedAt:        r.StartedAt,
		EndedAt:          r.EndedAt,
	}
	if r.Error != nil {
		run.Error = *r.Error
	}
	return run
}

// nullableJSON turns an empty payload into SQL NULL so a jsonb column keeps
// meaning "no payload" instead of "the empty object".
func nullableJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return string(raw)
}

// nullableString turns the empty string into SQL NULL for the nullable error
// column.
func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Ensure the aggregate still satisfies the standard accessor set as it grows.
var _ chatstore.IStore = (*Store)(nil)
