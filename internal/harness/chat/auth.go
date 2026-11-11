// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package chat implements the harness chat TUI client.
package chat

import (
	"fmt"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// TokenStore holds the auth tokens persisted to disk.
type TokenStore struct {
	Token     string `json:"token"`
	UserID    string `json:"user_id"`
	Name      string `json:"name"`
	ExpiresAt int64  `json:"expires_at"`
}

// LoadToken reads the stored JWT for server from the local SQLite store.
func LoadToken(server string) (*TokenStore, error) {
	path, err := store.DefaultPath()
	if err != nil {
		return nil, err
	}
	st, err := store.Open(path)
	if err != nil {
		return nil, err
	}
	defer st.Close()

	t, err := st.GetToken(server)
	if err == nil {
		return toTokenStore(t), nil
	}
	return nil, ErrNoToken
}

// SaveToken persists the token to the local SQLite store, keyed by server URL.
func SaveToken(server string, ts *TokenStore) error {
	path, err := store.DefaultPath()
	if err != nil {
		return err
	}
	st, err := store.Open(path)
	if err != nil {
		return err
	}
	defer st.Close()

	return st.PutToken(&store.Token{
		Server:    server,
		Token:     ts.Token,
		UserID:    ts.UserID,
		Name:      ts.Name,
		ExpiresAt: ts.ExpiresAt,
	})
}

// toTokenStore converts a store.Token into the chat TokenStore.
func toTokenStore(t *store.Token) *TokenStore {
	return &TokenStore{
		Token:     t.Token,
		UserID:    t.UserID,
		Name:      t.Name,
		ExpiresAt: t.ExpiresAt,
	}
}

// LoginResponse is the response from POST /v1/auth/login.
type LoginResponse struct {
	Token     string `json:"token"`
	UserID    string `json:"user_id"`
	Name      string `json:"name"`
	ExpiresAt int64  `json:"expires_at"`
}

// ErrNoToken is returned when no token exists in the store.
var ErrNoToken = fmt.Errorf("no auth token — run: harness chat login --backend <backend>")
