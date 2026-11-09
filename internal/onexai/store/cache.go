// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"database/sql"
	"errors"
	"time"
)

// Conversation mirrors chat.Conversation (client.go) so the cache stays free of
// a dependency on the chat package.
type Conversation struct {
	ID          string
	Type        string
	Name        string
	Backend     string
	UnreadCount int
}

// Message mirrors chat.HistoryMessage.
type Message struct {
	ID          string
	ConvID      string
	SenderID    string
	SenderName  string
	Content     string
	ContentType string
	CreateTime  int64
	IsBot       bool
}

// Image is cached image bytes plus its source metadata.
type Image struct {
	MsgID       string
	ConvID      string
	ContentType string
	Data        []byte
	Size        int
}

// UpsertConversations replaces the cached conversation list (and their unread
// counts). sort_order is assigned from iteration order to preserve the server's
// ordering on read-back.
func (s *Store) UpsertConversations(convs []Conversation) error {
	if s == nil {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.Exec(`DELETE FROM conversations_cache`); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO conversations_cache
		(id, type, name, backend, unread_count, sort_order, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().Unix()
	for i, c := range convs {
		if _, err := stmt.Exec(c.ID, c.Type, c.Name, c.Backend, c.UnreadCount, i, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListConversations returns cached conversations in original order.
func (s *Store) ListConversations() ([]Conversation, error) {
	if s == nil {
		return nil, nil
	}
	rows, err := s.db.Query(`SELECT id, type, name, backend, unread_count
		FROM conversations_cache ORDER BY sort_order ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Conversation
	for rows.Next() {
		var c Conversation
		if err := rows.Scan(&c.ID, &c.Type, &c.Name, &c.Backend, &c.UnreadCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpsertMessages inserts or replaces cached messages for a conversation.
func (s *Store) UpsertMessages(convID string, msgs []Message) error {
	if s == nil {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	stmt, err := tx.Prepare(`INSERT INTO messages_cache
		(id, conv_id, sender_id, sender_name, content, content_type, create_time, is_bot)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			conv_id = excluded.conv_id,
			sender_id = excluded.sender_id,
			sender_name = excluded.sender_name,
			content = excluded.content,
			content_type = excluded.content_type,
			create_time = excluded.create_time,
			is_bot = excluded.is_bot`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	bot := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	for _, m := range msgs {
		if _, err := stmt.Exec(m.ID, m.ConvID, m.SenderID, m.SenderName, m.Content,
			m.ContentType, m.CreateTime, bot(m.IsBot)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListMessages returns the most recent cached messages for a conversation
// (oldest first within the returned window). When limit <= 0, defaults to 50.
func (s *Store) ListMessages(convID string, limit int) ([]Message, error) {
	if s == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, conv_id, sender_id, sender_name, content, content_type, create_time, is_bot FROM (
			SELECT * FROM messages_cache WHERE conv_id = ? ORDER BY create_time DESC, id DESC LIMIT ?
		) ORDER BY create_time ASC, id ASC`, convID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Message
	for rows.Next() {
		var (
			m    Message
			bot  int
			time int64
		)
		if err := rows.Scan(&m.ID, &m.ConvID, &m.SenderID, &m.SenderName, &m.Content,
			&m.ContentType, &time, &bot); err != nil {
			return nil, err
		}
		m.CreateTime = time
		m.IsBot = bot != 0
		out = append(out, m)
	}
	return out, rows.Err()
}

// PutImage stores image bytes for a message id.
func (s *Store) PutImage(msgID, convID, contentType string, data []byte) error {
	if s == nil {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO images_cache (msg_id, conv_id, content_type, data, size, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(msg_id) DO UPDATE SET
			conv_id = excluded.conv_id,
			content_type = excluded.content_type,
			data = excluded.data,
			size = excluded.size`,
		msgID, convID, contentType, data, len(data), time.Now().Unix())
	return err
}

// GetImage returns cached image bytes/metadata, or ErrNotFound.
func (s *Store) GetImage(msgID string) (*Image, error) {
	if s == nil {
		return nil, ErrNotFound
	}
	var img Image
	err := s.db.QueryRow(`SELECT msg_id, conv_id, content_type, data, size FROM images_cache WHERE msg_id = ?`,
		msgID).Scan(&img.MsgID, &img.ConvID, &img.ContentType, &img.Data, &img.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &img, nil
}

// PruneImages deletes the oldest cached images until the total size is at or
// under maxBytes.
func (s *Store) PruneImages(maxBytes int64) error {
	if s == nil {
		return nil
	}
	if _, err := s.db.Exec(`DELETE FROM images_cache WHERE msg_id IN (
		SELECT msg_id FROM images_cache
		WHERE size > 0 AND created_at <= (
			SELECT created_at FROM (
				SELECT created_at, SUM(size) OVER (ORDER BY created_at ASC) AS running
				FROM images_cache
			) WHERE running > ? LIMIT 1
		)
	)`, maxBytes); err != nil {
		return err
	}
	return nil
}
