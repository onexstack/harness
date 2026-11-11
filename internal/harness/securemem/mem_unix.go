// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build linux || darwin

package securemem

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func platformAlloc(size int) ([]byte, uintptr, error) {
	b, err := unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		return nil, 0, fmt.Errorf("securemem: mmap %d bytes: %w", size, err)
	}
	return b, 0, nil
}

func platformFree(b []byte, _ uintptr) error {
	if b == nil {
		return nil
	}
	return unix.Munmap(b)
}

func platformLock(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	if err := unix.Mlock(b); err != nil {
		return fmt.Errorf("%w: %v", ErrLockFailed, err)
	}
	return nil
}

func platformUnlock(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	return unix.Munlock(b)
}
