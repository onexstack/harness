// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"errors"
	"time"
)

// CodeSession is a locally-persisted "编码" (coding) conversation entry.
//
// SessionID is the Claude Code session the entry is bound to. It is written
// when the entry is created and reused as `claude --resume <id>` on every later
// open, which is what makes a list entry a conversation rather than a label.
// WorkDir is the directory the session was started in: Claude Code resolves
// session ids per project directory, so resuming from anywhere else would look
// like a session that no longer exists.
type CodeSession struct {
	ID        int64
	Name      string
	SessionID string
	WorkDir   string
	CreatedAt time.Time
}

// ListCodeSessions returns all code sessions in creation order.
func (s *Store) ListCodeSessions() ([]CodeSession, error) {
	if s == nil {
		return nil, nil
	}
	rows, err := s.db.Query(
		`SELECT id, name, session_id, workdir, created_at FROM code_sessions ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CodeSession
	for rows.Next() {
		var (
			cs      CodeSession
			created int64
		)
		if err := rows.Scan(&cs.ID, &cs.Name, &cs.SessionID, &cs.WorkDir, &created); err != nil {
			return nil, err
		}
		cs.CreatedAt = time.Unix(created, 0)
		out = append(out, cs)
	}
	return out, rows.Err()
}

// CreateCodeSession inserts a new code session and returns its auto-increment id.
func (s *Store) CreateCodeSession(name, sessionID, workDir string) (int64, error) {
	if s == nil {
		return 0, errors.New("store is unavailable")
	}
	res, err := s.db.Exec(
		`INSERT INTO code_sessions (name, session_id, workdir, created_at) VALUES (?, ?, ?, ?)`,
		name, sessionID, workDir, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateCodeSessionSession rebinds a code session to a new Claude session id.
//
// It is what F3 (restart) writes: a session Claude Code no longer has cannot be
// resumed, and the entry has to be pointed at a fresh one instead of being
// deleted and recreated under a new name.
func (s *Store) UpdateCodeSessionSession(id int64, sessionID, workDir string) error {
	if s == nil {
		return errors.New("store is unavailable")
	}
	_, err := s.db.Exec(
		`UPDATE code_sessions SET session_id = ?, workdir = ? WHERE id = ?`,
		sessionID, workDir, id)
	return err
}
