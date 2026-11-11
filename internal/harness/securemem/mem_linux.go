// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build linux

package securemem

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func platformNoDump(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	if err := unix.Madvise(b, unix.MADV_DONTDUMP); err != nil {
		return fmt.Errorf("securemem: madvise(MADV_DONTDUMP): %w", err)
	}
	// Zero the pages in forked children. Best effort: kernels older than
	// 4.14 reject the advice.
	_ = unix.Madvise(b, unix.MADV_WIPEONFORK)
	return nil
}
