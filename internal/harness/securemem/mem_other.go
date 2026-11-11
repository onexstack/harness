// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !linux && !darwin && !windows

package securemem

func platformAlloc(int) ([]byte, uintptr, error) { return nil, 0, ErrUnsupported }
func platformFree([]byte, uintptr) error         { return ErrUnsupported }
func platformLock([]byte) error                  { return ErrUnsupported }
func platformUnlock([]byte) error                { return ErrUnsupported }
func platformNoDump([]byte) error                { return ErrUnsupported }
