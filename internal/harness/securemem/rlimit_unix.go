// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build linux || darwin

package securemem

import "golang.org/x/sys/unix"

// memlockTarget is the soft ceiling for RLIMIT_MEMLOCK. Only key material and
// the assets being used at the moment are locked, so this is a cap, not an
// allocation.
const memlockTarget = 64 << 20

// raiseMemlockLimit makes a best-effort attempt to allow a useful number of
// locked pages. macOS defaults to a very small limit; a refusal is not fatal
// because the lock is an optimisation on top of key isolation and zeroization.
func raiseMemlockLimit() {
	var lim unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_MEMLOCK, &lim); err != nil {
		return
	}
	target := uint64(memlockTarget)
	if lim.Max != unix.RLIM_INFINITY && lim.Max < target {
		target = lim.Max
	}
	if lim.Cur >= target {
		return
	}
	_ = unix.Setrlimit(unix.RLIMIT_MEMLOCK, &unix.Rlimit{Cur: target, Max: lim.Max})
}
