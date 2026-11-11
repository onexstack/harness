// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"os"
	"path/filepath"
)

// Handle identifies a launched service process. It is what gets persisted and
// what is re-verified on every later read — the database records it, but the
// process itself is the only thing that can confirm it is still the same one.
//
// # Why the start time and not just the pid
//
// A pid is reused. A stored pid that happens to be live again would make
// `status` report a running service and `stop` kill an unrelated process. The
// process start time is immutable for the life of a process, so the pair
// (pid, StartTimeMS) cannot be forged by reuse.
type Handle struct {
	Pid         int
	Pgid        int
	StartTimeMS int64
	BinPath     string
}

// LaunchSpec is everything needed to start one service.
type LaunchSpec struct {
	BinPath    string
	ConfigPath string
	LogPath    string
	// Dir is the working directory. It is the user's home, not the repo: viper
	// resolves a config file by name against the working directory and its
	// extension list includes "no extension", so a binary called
	// `ox-<service>-apiserver` sitting in the working directory is a candidate
	// config file, and reading it as YAML fails with "invalid trailing UTF-8
	// octet" — naming the config and blaming the YAML.
	Dir string
	// Args are appended after `--config <path>`.
	Args []string
	// Env are extra variables; the process environment is inherited first.
	Env map[string]string
}

// sameFile reports whether two paths denote the same file, resolving symlinks
// on both sides so a checkout reached through /var-versus/private/var or a
// symlinked path still compares equal to the path the kernel reports.
func sameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if ra, err := filepath.EvalSymlinks(a); err == nil {
		a = ra
	}
	if rb, err := filepath.EvalSymlinks(b); err == nil {
		b = rb
	}
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(sa, sb)
}
