// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !unix

package engine

import (
	"errors"
	"syscall"
)

// The local OneX services are darwin/arm64 binaries and the process model leans
// on POSIX sessions. There is no signal to name on a platform that cannot run
// them, and Spawn refuses before one would be sent.

func sigOf(string) syscall.Signal { return 0 }

func sigKill() syscall.Signal { return 0 }

func sigStop() syscall.Signal { return 0 }

func sigCont() syscall.Signal { return 0 }

// NamedSignal refuses rather than returning a signal that does nothing: a caller
// told "sent SIGUSR1" about a machine where nothing was sent has been lied to.
func NamedSignal(string) (syscall.Signal, error) {
	return 0, errors.New("signals are not a thing on this platform")
}
