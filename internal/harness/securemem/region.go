// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package securemem

import (
	"fmt"
	"os"
	"runtime"
	"sync"
)

// Region is a page-aligned anonymous mapping used for key material and
// decrypted asset bodies. It deliberately contains no Go pointers, so it is
// safe to lock, wipe and unmap independently of the Go heap.
//
// A Region is not safe to copy.
type Region struct {
	mu     sync.Mutex
	data   []byte // caller-visible prefix of alloc
	alloc  []byte // full page-rounded mapping
	handle uintptr
	locked bool
	freed  bool
}

// Alloc maps size bytes of anonymous, zero-filled memory. The returned Region
// exposes exactly size bytes through Bytes; the mapping is rounded up to the OS
// page size. A zero-size Region is valid and owns no mapping.
func Alloc(size int) (*Region, error) {
	if size < 0 {
		return nil, fmt.Errorf("securemem: negative size %d", size)
	}
	if size == 0 {
		return &Region{}, nil
	}
	page := os.Getpagesize()
	if size > int(^uint(0)>>1)-page {
		return nil, fmt.Errorf("securemem: size %d overflows the address space", size)
	}
	mapped := (size + page - 1) &^ (page - 1)
	alloc, handle, err := platformAlloc(mapped)
	if err != nil {
		return nil, err
	}
	return &Region{data: alloc[:size], alloc: alloc, handle: handle}, nil
}

// Bytes returns the caller-visible window. It returns nil after Free. The
// slice must not be retained past Free; it points into the mapping, not the
// Go heap.
func (r *Region) Bytes() []byte {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.freed {
		return nil
	}
	return r.data
}

// Len returns the caller-requested size.
func (r *Region) Len() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.freed {
		return 0
	}
	return len(r.data)
}

// Lock pins the mapping so it cannot be swapped out. Failure is reported as
// ErrLockFailed; callers should warn once and continue, because the lock is
// quota-limited on macOS and Windows.
func (r *Region) Lock() error {
	if r == nil {
		return ErrRegionClosed
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.freed {
		return ErrRegionClosed
	}
	if r.locked || len(r.alloc) == 0 {
		return nil
	}
	if err := platformLock(r.alloc); err != nil {
		return err
	}
	r.locked = true
	return nil
}

// Unlock releases a previous Lock.
func (r *Region) Unlock() error {
	if r == nil {
		return ErrRegionClosed
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.freed {
		return ErrRegionClosed
	}
	if !r.locked {
		return nil
	}
	err := platformUnlock(r.alloc)
	r.locked = false
	return err
}

// NoDump asks the kernel to exclude the mapping from core dumps where the
// platform supports it (Linux MADV_DONTDUMP). Darwin relies on RLIMIT_CORE=0
// set by Init; Windows has no equivalent.
func (r *Region) NoDump() error {
	if r == nil {
		return ErrRegionClosed
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.freed {
		return ErrRegionClosed
	}
	return platformNoDump(r.alloc)
}

// Wipe overwrites the caller-visible bytes with zeroes. It is idempotent.
func (r *Region) Wipe() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.freed {
		return
	}
	Zero(r.data)
}

// Free wipes, unlocks and unmaps the Region. It is idempotent. The region's
// bytes are made inaccessible by the platform unmap, so a stale reference
// cannot read secrets.
func (r *Region) Free() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.freed {
		return nil
	}
	Zero(r.data)
	var unlockErr error
	if r.locked {
		unlockErr = platformUnlock(r.alloc)
		r.locked = false
	}
	freeErr := platformFree(r.alloc, r.handle)
	r.freed = true
	r.data = nil
	r.alloc = nil
	r.handle = 0
	if freeErr != nil {
		return freeErr
	}
	return unlockErr
}

// Zero overwrites b with zeroes. It is safe to call on any slice, including
// ordinary Go heap memory, and is used for the temporary copies that must
// exist before a value is moved into a Region.
//
// The explicit loop plus KeepAlive is intentional: a plain assignment can be
// eliminated once the compiler proves the buffer is dead.
//
//go:noinline
func Zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
	runtime.KeepAlive(b)
}
