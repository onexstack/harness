// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import "errors"

// The sentinels the command layer maps onto exit codes and messages. They are
// matched with errors.Is rather than by inspecting strings, so a caller can
// tell "port held by someone else" from "did not come up in time" without
// depending on the wording of either.
var (
	// ErrNoRepo means the onex checkout could not be located.
	ErrNoRepo = errors.New("cannot locate the onex checkout")
	// ErrBadCatalog means the service catalog is unusable (unknown service,
	// duplicate entry, no services at all).
	ErrBadCatalog = errors.New("invalid service catalog")
	// ErrUnsupported means this platform has no service lifecycle implementation.
	ErrUnsupported = errors.New("service lifecycle is not supported on this platform")
	// ErrNoBinary means the built executable is not on disk. It is worded for
	// the line it ends up on: "failed: no binary _output/…/ox-iam-apiserver",
	// which is already long without four more words in front of it.
	ErrNoBinary = errors.New("no binary")
	// ErrNoConfig means neither the machine's nor the committed config exists.
	ErrNoConfig = errors.New("service config is missing")
	// ErrPortHeld means a start was refused because something already listens.
	ErrPortHeld = errors.New("port is already in use")
	// ErrForeignListener means the port is held by a process that is not this
	// service — reported, never signalled.
	ErrForeignListener = errors.New("port is held by another process")
	// ErrHealthTimeout means the process never became ready within its budget.
	ErrHealthTimeout = errors.New("service did not become healthy in time")
	// ErrNotRunning means a stop was asked of something already stopped.
	ErrNotRunning = errors.New("service is not running")
)
