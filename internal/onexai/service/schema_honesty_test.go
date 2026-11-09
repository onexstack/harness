// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests in this file are for fields the schema used to promise and nothing
// used. Each one asserts the promise now holds — that is the whole of what they
// have in common.

func TestADisabledProcessIsNotInTheCatalog(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  alpha:
    port: none
  beta:
    port: none
    disabled: true
`, "")

	if got := cfg.Names(); !equalStrings(got, []string{"alpha"}) {
		t.Errorf("names = %v, want only the one that is not disabled", got)
	}
	if cfg.Has("beta") {
		t.Error("a disabled process is still in the catalog, so it would be started")
	}
}

// TestDependingOnADisabledProcessIsRefused: a disabled process is dropped
// before anything runs, so waiting on one would wait forever. Said at load
// rather than discovered as a hang.
func TestDependingOnADisabledProcessIsRefused(t *testing.T) {
	err := loadError(t, `version: 2
processes:
  beta:
    port: none
    disabled: true
  alpha:
    port: none
    depends_on:
      beta: {}
`)
	if !strings.Contains(err.Error(), "disabled") {
		t.Errorf("error = %v, want it to say the dependency is disabled", err)
	}
}

// TestAProcessEnvFileIsRead: the file is a process's own, and it was being
// copied around by Clone and read by nobody.
func TestAProcessEnvFileIsRead(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	writeFile(t, filepath.Join(repo, CatalogFile), `version: 2
processes:
  alpha:
    port: none
    env_file: [alpha.env]
    env:
      FROM_ENV: inline
`)
	writeFile(t, filepath.Join(repo, "alpha.env"), "FROM_FILE=file\nSHARED=from-file\n")

	cfg, err := Load(LoadOptions{Repo: repo, HomeDir: filepath.Join(root, "home"), WorkDir: repo, Stderr: os.Stderr})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	vars := cfg.ProcessEnvFileValues(cfg.Process("alpha"))
	if vars["FROM_FILE"] != "file" {
		t.Errorf("the process's env file was not read: %v", vars)
	}
	if _, ok := vars["FROM_ENV"]; ok {
		t.Error("the file's own variables were mixed with the process's inline ones")
	}
}

// TestShutdownInOrderIsTrueUnlessSaid is the reason the field is a pointer: a
// bool's zero value is false, and this one means true.
func TestShutdownInOrderIsTrueUnlessSaid(t *testing.T) {
	unsaid, _ := loadTest(t, "version: 2\nprocesses:\n  alpha:\n    port: none\n", "")
	if !unsaid.ShutdownInOrder() {
		t.Error("a catalog that says nothing about shutdown order is not ordered")
	}

	off, _ := loadTest(t, `version: 2
ordered_shutdown: false
processes:
  alpha:
    port: none
`, "")
	if off.ShutdownInOrder() {
		t.Error("ordered_shutdown: false was ignored")
	}
}
