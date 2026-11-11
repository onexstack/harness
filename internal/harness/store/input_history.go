// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"time"
)

// AddInputHistory records a submitted chat input line. convID is empty for the
// global (cross-conversation) history.
func (s *Store) AddInputHistory(convID, text string) error {
	if s == nil {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO chat_input_history (conv_id, text, created_at) VALUES (?, ?, ?)`,
		convID, text, time.Now().Unix())
	return err
}

// ListInputHistory returns the most recent input lines for convID (oldest
// first among the returned window, matching InputBox.history semantics). When
// limit <= 0, defaults to 1000.
func (s *Store) ListInputHistory(convID string, limit int) ([]string, error) {
	if s == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 1000
	}
	rows, err := s.db.Query(`SELECT text FROM (
			SELECT text, id FROM chat_input_history WHERE conv_id = ?
			ORDER BY id DESC LIMIT ?
		) ORDER BY id ASC`, convID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
