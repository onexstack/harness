// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"database/sql"
	"errors"
	"time"
)

// Token is a persisted auth token, keyed by a "server" string.
//
// # What the key means
//
// Two producers share this table:
//
//   - the chat client, keyed by the oai-chat-apiserver's URL;
//   - the OneX machine credential, keyed by `<gateway>#machine` so it cannot
//     collide with a chat row for the same host.
//
// Scheme is what separates them on the wire: a chat token is presented as a
// Bearer token, a machine token as DPoP with a proof.
type Token struct {
	Server    string
	Token     string
	UserID    string
	Name      string
	ExpiresAt int64
	// RefreshAt is when the holder decided this token should be replaced, set
	// from the lifetime the issuer reported. Zero on rows written before the
	// column existed, which the reader treats as "replace at expiry".
	RefreshAt int64

	// Scheme is the Authorization scheme the token must be presented with:
	// "Bearer" for chat, "DPoP" for a machine token. Empty on rows written
	// before this column existed.
	Scheme string
	// AKSKID and JKT identify the access key a machine token was bought with and
	// the client key it is bound to. Display-only; see internal/harness/auth.
	AKSKID string
	JKT    string
}

// tokenColumns is the select list, in the order GetToken scans.
const tokenColumns = `server, token, user_id, name, expires_at, refresh_at, scheme, aksk_id, jkt`

// GetToken returns the token for server, or ErrNotFound.
func (s *Store) GetToken(server string) (*Token, error) {
	if s == nil {
		return nil, ErrNotFound
	}
	var t Token
	err := s.db.QueryRow(`SELECT `+tokenColumns+` FROM auth_tokens WHERE server = ?`, server).
		Scan(&t.Server, &t.Token, &t.UserID, &t.Name, &t.ExpiresAt, &t.RefreshAt,
			&t.Scheme, &t.AKSKID, &t.JKT)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// PutToken upserts a token for its server URL.
func (s *Store) PutToken(t *Token) error {
	if s == nil {
		return errors.New("store is unavailable")
	}
	_, err := s.db.Exec(`INSERT INTO auth_tokens
			(server, token, user_id, name, expires_at, refresh_at, scheme, aksk_id, jkt, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(server) DO UPDATE SET
			token = excluded.token,
			user_id = excluded.user_id,
			name = excluded.name,
			expires_at = excluded.expires_at,
			refresh_at = excluded.refresh_at,
			scheme = excluded.scheme,
			aksk_id = excluded.aksk_id,
			jkt = excluded.jkt,
			updated_at = excluded.updated_at`,
		t.Server, t.Token, t.UserID, t.Name, t.ExpiresAt, t.RefreshAt,
		t.Scheme, t.AKSKID, t.JKT, time.Now().Unix())
	return err
}

// DeleteToken removes the token for server.
func (s *Store) DeleteToken(server string) error {
	if s == nil {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM auth_tokens WHERE server = ?`, server)
	return err
}
