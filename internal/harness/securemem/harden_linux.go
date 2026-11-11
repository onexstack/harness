// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build linux

package securemem

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// harden disables core dumps and clears dumpability. Both are mandatory:
// without them a crash, or another process with the same UID, can read the
// decrypted mappings.
func harden() error {
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{Cur: 0, Max: 0}); err != nil {
		return fmt.Errorf("%w: setrlimit(RLIMIT_CORE): %v", ErrHardeningFailed, err)
	}
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		return fmt.Errorf("%w: prctl(PR_SET_DUMPABLE): %v", ErrHardeningFailed, err)
	}
	raiseMemlockLimit()
	return nil
}
