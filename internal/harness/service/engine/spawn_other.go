// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !unix

package engine

import (
	"code.feizaonet.com/ai/harness/internal/harness/service"
)

// The local OneX services are darwin/arm64 binaries and the process model leans
// on POSIX sessions. Rather than pretend otherwise on a platform that cannot
// run them, both of these report why instead of silently doing nothing.

// Spawn is unavailable on this platform.
func Spawn(LaunchSpec) (Running, error) { return nil, service.ErrUnsupported }

// Adopt is unavailable on this platform.
func Adopt(service.Handle) Running { return nil }
