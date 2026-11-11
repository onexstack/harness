// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !linux && !darwin && !windows

package securemem

// harden fails closed on an unsupported platform: a release build must not
// silently run without the mitigations it claims to have.
func harden() error { return ErrUnsupported }
