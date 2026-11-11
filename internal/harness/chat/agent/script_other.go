// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !unix && !windows

package agent

import "os"

// materializeScript is the fallback for platforms without /dev/fd or
// delete-on-close semantics. The temporary file is removed when the bridge
// closes.
func materializeScript(content string) (string, []*os.File, func(), error) {
	file, err := os.CreateTemp("", "harness-agent-*.mjs")
	if err != nil {
		return "", nil, nil, err
	}
	path := file.Name()
	cleanup := func() { _ = os.Remove(path) }
	if _, err := file.WriteString(content); err != nil {
		_ = file.Close()
		cleanup()
		return "", nil, nil, err
	}
	if err := file.Close(); err != nil {
		cleanup()
		return "", nil, nil, err
	}
	return path, nil, cleanup, nil
}
