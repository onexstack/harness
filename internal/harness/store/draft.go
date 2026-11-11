// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"database/sql"
	"errors"
	"time"
)

// GetDraft returns the unsent draft for a conversation, or ("", nil) when none.
func (s *Store) GetDraft(convID string) (string, error) {
	if s == nil {
		return "", nil
	}
	var text string
	err := s.db.QueryRow(`SELECT text FROM chat_drafts WHERE conv_id = ?`, convID).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return text, nil
}

// PutDraft stores an unsent draft for a conversation. An empty text clears it.
func (s *Store) PutDraft(convID, text string) error {
	if s == nil {
		return nil
	}
	if text == "" {
		_, err := s.db.Exec(`DELETE FROM chat_drafts WHERE conv_id = ?`, convID)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO chat_drafts (conv_id, text, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(conv_id) DO UPDATE SET text = excluded.text, updated_at = excluded.updated_at`,
		convID, text, time.Now().Unix())
	return err
}

// DeleteDraft removes a conversation's draft.
func (s *Store) DeleteDraft(convID string) error {
	if s == nil {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM chat_drafts WHERE conv_id = ?`, convID)
	return err
}
