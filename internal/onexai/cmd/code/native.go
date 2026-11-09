// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package code

import (
	"fmt"
	"os"
	"os/exec"
)

// runNative is Plan A: hand the caller's terminal verbatim to the real `claude`
// binary. Because `claude` inherits the caller's tty file descriptors, its Ink
// frontend detects a TTY and runs interactively — raw mode, window resizes,
// Ctrl-C, and all — exactly as if it were invoked directly. No PTY wrapper is
// required: claude manages the terminal's raw/cooked state itself.
func (o *Options) runNative(args []string) error {
	bin, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("claude binary not found in PATH (required by --native): %w", err)
	}

	cmd := exec.Command(bin, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()

	// Run blocks until claude exits; its exit code propagates unchanged.
	return cmd.Run()
}
