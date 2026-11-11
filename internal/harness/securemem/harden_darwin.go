// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build darwin

package securemem

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// harden disables core dumps and asks the kernel to deny future debugger
// attachments.
//
// The kinfo check runs first: if a debugger is already attached, returning a
// normal error is better than letting PT_DENY_ATTACH deliver SIGKILL before
// the caller can report anything.
func harden() error {
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{Cur: 0, Max: 0}); err != nil {
		return fmt.Errorf("%w: setrlimit(RLIMIT_CORE): %v", ErrHardeningFailed, err)
	}
	if _, debugged, err := inspectDebugger(); err != nil {
		return fmt.Errorf("%w: %v", ErrTamperDetected, err)
	} else if debugged {
		return ErrDebuggerDetected
	}
	// Best effort. If the platform refuses, inspectDebugger still catches a
	// later attach.
	_ = unix.PtraceDenyAttach()
	raiseMemlockLimit()
	return nil
}
