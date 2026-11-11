// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// An existing database is brought to the AK/SK-only shape on open.
//
// # What must survive, and what must not
//
// The table is shared with the chat client, so a migration that dropped the
// whole thing would log every chat user out; a migration that kept the session
// rows would leave a credential nothing can present. The three row kinds are
// therefore seeded together and asserted separately.
func TestPruneAuthTokensRemovesSessionRowsAndLegacyColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.db")
	seedLegacyAuthTokens(t, path)

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	if _, err := st.GetToken("http://gw.example.com:8889#session"); err == nil {
		t.Fatal("a session row survived a migration that removed the credential kind")
	}

	machine, err := st.GetToken("http://gw.example.com:8889#machine")
	if err != nil {
		t.Fatalf("machine token: %v", err)
	}
	if machine.Token != "machine-token" || machine.Scheme != "DPoP" || machine.AKSKID != "aksk-1" || machine.JKT != "thumb" {
		t.Fatalf("machine row lost its columns: %+v", machine)
	}

	chat, err := st.GetToken("http://chat.example.com:9180")
	if err != nil {
		t.Fatalf("chat token: %v", err)
	}
	if chat.Token != "chat-token" {
		t.Fatalf("chat row = %+v, want its token preserved", chat)
	}

	columns, err := tableColumns(st.db, "auth_tokens")
	if err != nil {
		t.Fatalf("tableColumns: %v", err)
	}
	for _, gone := range []string{"refresh_token", "kind"} {
		if columns[gone] {
			t.Errorf("column %q still exists after the migration", gone)
		}
	}
	for _, kept := range []string{"refresh_at", "scheme", "aksk_id", "jkt"} {
		if !columns[kept] {
			t.Errorf("column %q was dropped but is still read", kept)
		}
	}

	// Opening twice is the ordinary case: every CLI invocation opens the table.
	st.Close()
	again, err := Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer again.Close()
	if _, err := again.GetToken("http://gw.example.com:8889#machine"); err != nil {
		t.Fatalf("machine row after a second migration: %v", err)
	}
}

// seedLegacyAuthTokens writes a database in the shape the removed session
// credential left behind.
func seedLegacyAuthTokens(t *testing.T, path string) {
	t.Helper()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}
	defer db.Close()

	_, err = db.Exec(`CREATE TABLE auth_tokens (
		server         TEXT PRIMARY KEY,
		token          TEXT NOT NULL,
		user_id        TEXT NOT NULL,
		name           TEXT NOT NULL,
		expires_at     INTEGER NOT NULL,
		updated_at     INTEGER NOT NULL,
		refresh_token  TEXT NOT NULL DEFAULT '',
		refresh_at     INTEGER NOT NULL DEFAULT 0,
		scheme         TEXT NOT NULL DEFAULT '',
		kind           TEXT NOT NULL DEFAULT '',
		aksk_id        TEXT NOT NULL DEFAULT '',
		jkt            TEXT NOT NULL DEFAULT ''
	)`)
	if err != nil {
		t.Fatalf("create legacy table: %v", err)
	}

	rows := []struct {
		server, token, scheme, kind, aksk, jkt string
	}{
		{"http://gw.example.com:8889#session", "session-token", "Bearer", "session", "", ""},
		{"http://gw.example.com:8889#machine", "machine-token", "DPoP", "machine", "aksk-1", "thumb"},
		{"http://chat.example.com:9180", "chat-token", "", "", "", ""},
	}
	for _, r := range rows {
		_, err := db.Exec(`INSERT INTO auth_tokens
			(server, token, user_id, name, expires_at, updated_at, refresh_token, refresh_at, scheme, kind, aksk_id, jkt)
			VALUES (?, ?, 'user-1', 'colin', 1, 1, 'refresh', 1, ?, ?, ?, ?)`,
			r.server, r.token, r.scheme, r.kind, r.aksk, r.jkt)
		if err != nil {
			t.Fatalf("insert %s: %v", r.server, err)
		}
	}
}
