// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"time"
)

// AddShellCommand records a shell command. Deduplication against the previous
// entry is left to the caller (the in-memory ring buffer already handles it).
func (s *Store) AddShellCommand(cmd string) error {
	if s == nil {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO shell_history (cmd, created_at) VALUES (?, ?)`,
		cmd, time.Now().Unix())
	return err
}

// ListShellCommands returns the most recent shell commands (oldest first among
// the returned window). When limit <= 0, defaults to 1000.
func (s *Store) ListShellCommands(limit int) ([]string, error) {
	if s == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 1000
	}
	rows, err := s.db.Query(`SELECT cmd FROM (
			SELECT cmd, id FROM shell_history ORDER BY id DESC LIMIT ?
		) ORDER BY id ASC`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
