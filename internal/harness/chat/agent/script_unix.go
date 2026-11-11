// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package agent

import (
	"fmt"
	"os"
)

// materializeScript writes the helper to a temporary file, opens it read-only
// and unlinks it. The child receives the open descriptor as fd 3 and opens
// /dev/fd/3, so the script never exists as a readable path after this function
// returns.
func materializeScript(content string) (string, []*os.File, func(), error) {
	file, err := os.CreateTemp("", "harness-agent-*.mjs")
	if err != nil {
		return "", nil, nil, err
	}
	path := file.Name()
	remove := func() { _ = os.Remove(path) }

	if _, err := file.WriteString(content); err != nil {
		_ = file.Close()
		remove()
		return "", nil, nil, err
	}
	if err := file.Close(); err != nil {
		remove()
		return "", nil, nil, err
	}

	readable, err := os.Open(path)
	if err != nil {
		remove()
		return "", nil, nil, err
	}
	if err := os.Remove(path); err != nil {
		_ = readable.Close()
		return "", nil, nil, fmt.Errorf("agent: unlink helper script: %w", err)
	}

	return "/dev/fd/3", []*os.File{readable}, func() { _ = readable.Close() }, nil
}
