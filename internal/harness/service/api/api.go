// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package api is the control surface a running `compose up` answers on, and the
// client that reaches it.
//
// # What it is for
//
// A supervisor knows things nothing on disk can: whether a service is answering
// or merely alive, how long a backoff has left, how many times something has
// been restarted. It is also the only party that can stop a process which is
// between incarnations. `compose ls` asks it, `compose stop` asks it, and anything else
// that wants to watch or drive a checkout can ask it too.
//
// # Why the socket comes first and TCP is opt-in
//
// The default endpoint is a unix socket under ~/.harness/run, mode 0600. There
// is nothing to authenticate because there is nothing to reach: the file
// permission is the access control, and it is the same one the state database
// already relies on. TCP exists for the cases that need it — another machine,
// a container, a browser — and it is off until it is asked for and has a token.
//
// # It is a cache of nothing
//
// Nothing here is the source of truth. The control surface holds no state of
// its own: it reads the supervisor's snapshot and forwards commands to it. A
// supervisor that is not running has no endpoint, and every caller falls back
// to reading the state rows, which is what they did before there was an API.
package api

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
)

// DefaultTCPAddr is where the server listens when asked for TCP.
//
// It is 8091 because 8090 is `harness mcp`'s default and the services themselves
// use 8180-8199: a port that collides with either would be found by the wrong
// program first.
const DefaultTCPAddr = "127.0.0.1:8091"

// Process is one process as the API reports it.
//
// It is an alias rather than a copy: the shape a reader wants and the shape the
// domain layer already has are the same one, and two structs with the same
// fields would be two things to keep in step for no reason.
type Process = service.SupervisedProcess

// State is the whole project.
type State struct {
	// Namespace is the checkout's label, which is what a reader recognises.
	Namespace string `json:"namespace"`
	// Processes are in dependency order, which is the order they start in.
	Processes []Process `json:"processes"`
	// At is when the snapshot was taken, so a reader can tell how stale it is.
	At time.Time `json:"at"`
}

// maxSocketPath is how long a socket path may be.
//
// The real limit is the kernel's, around a hundred bytes, and it is not a
// number this package can ask for: exceeding it fails at bind time with
// "invalid argument", which says nothing about the path being too long. So the
// threshold is deliberately under the smallest of them.
const maxSocketPath = 96

// SocketPath is where a checkout's supervisor listens.
//
// The name is a hash of the namespace key — the same key the state rows are
// scoped by — so that two checkouts on one machine get two sockets and neither
// has to know the other's path. A hash rather than the path itself because the
// limit below is on the whole path, and hashing the key is what keeps the
// variable part of it to sixteen characters.
func SocketPath(namespaceKey string) (string, error) {
	dir, err := runDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, shortHash(namespaceKey)+".sock")
	if len(path) <= maxSocketPath {
		return path, nil
	}
	// A home directory long enough to push it over. The socket goes to the
	// temporary directory, which is short on every system this runs on; the
	// file mode is still 0600, so who may use it is unchanged, and the name is
	// still the key's hash, so two checkouts still get two sockets.
	return filepath.Join(os.TempDir(), "harness-"+shortHash(namespaceKey)+".sock"), nil
}

// runDir is where the sockets live: beside the database, for the same reason —
// it is this user's state, and one permission covers both.
func runDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".harness", "run"), nil
}

// shortHash turns a key into sixteen hex characters.
func shortHash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}
