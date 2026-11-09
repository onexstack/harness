// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"encoding/base64"
	"os"
	"os/exec"
	"runtime"
)

// copyToClipboard copies s to the system clipboard. It writes an OSC52 escape
// sequence to the terminal (works over SSH and in most modern terminals) and,
// on macOS/Linux/Windows, also pipes to a native clipboard tool as a fallback.
// Best-effort: errors are ignored.
func copyToClipboard(s string) {
	// OSC52: ESC ] 52 ; c ; <base64> BEL
	enc := base64.StdEncoding.EncodeToString([]byte(s))
	_, _ = os.Stdout.WriteString("\x1b]52;c;" + enc + "\a")

	// Native fallback per OS.
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "linux":
		if _, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command("xclip", "-selection", "clipboard")
		} else if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command("wl-copy")
		}
	case "windows":
		cmd = exec.Command("clip")
	}
	if cmd == nil {
		return
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		return
	}
	_, _ = in.Write([]byte(s))
	_ = in.Close()
	_ = cmd.Wait()
}
