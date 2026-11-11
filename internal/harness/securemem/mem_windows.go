// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build windows

package securemem

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

func platformAlloc(size int) ([]byte, uintptr, error) {
	addr, err := windows.VirtualAlloc(
		0,
		uintptr(size),
		windows.MEM_COMMIT|windows.MEM_RESERVE,
		windows.PAGE_READWRITE,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("securemem: VirtualAlloc %d bytes: %w", size, err)
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(addr)), size), addr, nil
}

func platformFree(_ []byte, handle uintptr) error {
	if handle == 0 {
		return nil
	}
	return windows.VirtualFree(handle, 0, windows.MEM_RELEASE)
}

func platformLock(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	if err := windows.VirtualLock(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))); err != nil {
		return fmt.Errorf("%w: %v", ErrLockFailed, err)
	}
	return nil
}

func platformUnlock(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	return windows.VirtualUnlock(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
}

// platformNoDump is a no-op on Windows. VirtualLock keeps locked pages out of
// the page file; a privileged process can still create a full dump.
func platformNoDump([]byte) error { return nil }
