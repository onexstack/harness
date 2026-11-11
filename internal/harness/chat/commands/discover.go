// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package commands

import (
	"os"
	"path/filepath"
	"strings"
)

// DiscoverLocal scans dir for harness-* executables and registers each as a
// local command in r. Used for client-side tab completion without a server.
func DiscoverLocal(r *Registry, dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "harness-") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.Mode()&0o111 == 0 {
			continue
		}
		cmdName := strings.TrimPrefix(name, "harness-")
		cmdName = strings.TrimSuffix(cmdName, ".sh")
		r.Register(CommandInfo{
			Name:  cmdName,
			Short: "Custom command: " + cmdName,
			Group: "Custom",
		})
		_ = filepath.Join(dir, name) // binPath available if needed later
	}
	return nil
}
