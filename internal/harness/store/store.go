// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package store centralizes the harness CLI's local persistent state in a single
// SQLite database. It owns the DB open/migration lifecycle plus per-domain
// repositories (auth tokens, app config, code sessions, chat input history,
// drafts, shell history, and the chat cache).
//
// The package deliberately imports no other harness package (chat/tui/shell)
// so it can be reused without import cycles; callers adapt their own types.
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (CGO_ENABLED=0 friendly)
)

// ErrNotFound is returned when a lookup key has no matching row.
var ErrNotFound = fmt.Errorf("not found")

// Store is a handle to the local SQLite database.
type Store struct {
	db *sql.DB
}

// DefaultPath returns the default SQLite path for the CLI's local state:
// $HOME/.harness/harness.db.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".harness", "harness.db"), nil
}

// Open opens (creating if necessary) the SQLite database at path, applies
// migrations, and returns a ready Store.
//
// # The permissions are 0700 on the directory and 0600 on the file
//
// This database holds credentials. A session token from `harness auth login` is a
// bearer token: it needs no key, and anyone who can read it can present it. Even
// the machine token — which is bound to a key that lives elsewhere — is worth
// not publishing, and the refresh token beside it is worth considerably less
// than nothing.
//
// The defaults would be 0755 and 0644, because that is what MkdirAll and SQLite
// do. So both are set explicitly, and the directory is chmod'ed as well as
// created with the mode: MkdirAll leaves an existing directory's permissions
// alone, and ~/.harness already exists on every machine that has run this CLI
// before.
func Open(path string) (*Store, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	// Best effort: a directory the user has deliberately loosened is their
	// decision, and refusing to start over it would be worse than the
	// loosening.
	_ = os.Chmod(dir, 0o700)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// WAL allows concurrent readers during writes; a single connection keeps
	// writes serialized and avoids SQLITE_BUSY under Bubble Tea's goroutines.
	if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		_ = db.Close()
		return nil, err
	}
	// One connection serializes writes inside this process only. Two processes
	// share this file: a running `harness compose up` writes supervisor state while a
	// `harness compose stop` typed in another terminal writes the same rows. WAL keeps
	// those writers from blocking readers, not from blocking each other, so
	// without a busy timeout the loser of that race fails outright instead of
	// waiting the milliseconds the winner needs. The service supervisor's stop
	// epoch depends on that write landing.
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		_ = db.Close()
		return nil, err
	}
	db.SetMaxOpenConns(1)

	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}

	// After the file exists, so a database this call created is tightened too.
	// The -wal and -shm siblings SQLite writes alongside it take their mode from
	// the database file, so this covers them as well.
	_ = os.Chmod(path, 0o600)

	return &Store{db: db}, nil
}

// Close closes the underlying database.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	return s.db.Close()
}
