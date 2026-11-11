// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"path/filepath"
)

// NamespaceKey is the identity of a namespace: its catalog root, absolute and
// symlink-free.
//
// # Why it resolves symlinks
//
// The same checkout reached as ~/ws/onex and as /Users/x/ws/onex — or, on
// macOS, as /var/folders/... and /private/var/folders/... — would otherwise be
// two namespaces: two entries in the machine's list, and two sets of state rows
// for one set of services.
//
// # Why it lives in this package
//
// It is the key the local service state is stored under, so it belongs with the
// store rather than with any one caller's idea of a checkout. Config.repoRoot
// keeps the path as it was given (harness's absPath deliberately does not
// resolve links); this is used only where identity is the question.
func NamespaceKey(path string) string {
	if path == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}
