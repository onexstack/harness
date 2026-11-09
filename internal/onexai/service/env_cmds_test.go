// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// loadInRepo builds a catalog at a known path, so that a test can put files
// beside it — a `.env`, which is a file in a checkout and not a value in one.
func loadInRepo(t *testing.T, files map[string]string) (*Config, string) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	for name, body := range files {
		writeFile(t, filepath.Join(repo, name), body)
	}
	cfg, err := Load(LoadOptions{Repo: repo, HomeDir: root, WorkDir: repo, Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg, repo
}

func TestRunEnvCmdsReturnsWhatTheyPrinted(t *testing.T) {
	cfg, _ := loadInRepo(t, map[string]string{
		CatalogFile: `version: 2
env_cmds:
  GREETING: "echo   hello  "
  WHERE: "pwd"
processes:
  alpha:
    port: none
`,
	})

	values, errs := cfg.RunEnvCmds(context.Background())
	if len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	// Trimmed: a command's newline is punctuation, not part of the value.
	if values["GREETING"] != "hello" {
		t.Errorf("GREETING = %q, want %q", values["GREETING"], "hello")
	}
	if values["WHERE"] != cfg.RepoRoot() {
		t.Errorf("WHERE = %q, want the checkout %q", values["WHERE"], cfg.RepoRoot())
	}
	if cfg.EnvCmdValues() != nil {
		t.Error("RunEnvCmds recorded the values itself; the caller decides what to keep")
	}
}

// TestAnEnvCmdThatFailsIsReportedAndLeftOut: the variables that did work are
// still worth having, and a start that refused to happen because `git` is not
// installed would be a bad trade — but the failure has to be said out loud, or
// it looks like a variable that is mysteriously empty.
func TestAnEnvCmdThatFailsIsReportedAndLeftOut(t *testing.T) {
	cfg, _ := loadInRepo(t, map[string]string{
		CatalogFile: `version: 2
env_cmds:
  GOOD: "echo yes"
  BAD: "exit 3"
processes:
  alpha:
    port: none
`,
	})

	values, errs := cfg.RunEnvCmds(context.Background())
	if values["GOOD"] != "yes" {
		t.Errorf("GOOD = %q, want %q", values["GOOD"], "yes")
	}
	if _, ok := values["BAD"]; ok {
		t.Error("a command that failed produced a value")
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "BAD") {
		t.Errorf("errors = %v, want one naming BAD", errs)
	}
}

// TestAnEnvCmdThatHangsIsCutOff: a value is wanted before anything starts, so a
// command that never returns must not hold the whole start open.
func TestAnEnvCmdThatHangsIsCutOff(t *testing.T) {
	cfg, _ := loadInRepo(t, map[string]string{
		CatalogFile: `version: 2
env_cmds:
  SLOW: "sleep 5"
processes:
  alpha:
    port: none
`,
	})

	started := time.Now()
	values, errs := cfg.RunEnvCmds(context.Background())
	elapsed := time.Since(started)

	if len(errs) != 1 {
		t.Fatalf("errors = %v, want the timeout reported", errs)
	}
	if _, ok := values["SLOW"]; ok {
		t.Error("a command that timed out produced a value")
	}
	if elapsed > EnvCmdTimeout+time.Second {
		t.Errorf("waited %s, want about %s", elapsed, EnvCmdTimeout)
	}
}

// TestTheProjectEnvironmentStacksInOrder: a .env is the file a checkout
// carries, `environment:` is what the catalog says about this project, and an
// env_cmds entry exists because the value could not be written down — so each
// is a more deliberate statement than the one before it.
func TestTheProjectEnvironmentStacksInOrder(t *testing.T) {
	cfg, repo := loadInRepo(t, map[string]string{
		"dot.env": "SHARED=from-file\nFILE_ONLY=1\n",
		CatalogFile: `version: 2
env_file: [dot.env]
environment:
  SHARED: from-catalog
  WRITTEN_ONLY: yes
env_cmds:
  SHARED: "echo from-command"
  COMPUTED_ONLY: "echo 42"
processes:
  alpha:
    port: none
    env:
      SHARED: from-process
      OWN_ONLY: "1"
    env_file: [own.env]
`,
	})
	writeFile(t, filepath.Join(repo, "own.env"), "SHARED=from-process-file\nOWN_FILE_ONLY=1\n")

	values, errs := cfg.RunEnvCmds(context.Background())
	if len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	cfg.SetEnvCmdValues(values)

	env := cfg.ProjectEnv()
	for k, want := range map[string]string{
		"SHARED":        "from-command",
		"FILE_ONLY":     "1",
		"WRITTEN_ONLY":  "yes",
		"COMPUTED_ONLY": "42",
	} {
		if env[k] != want {
			t.Errorf("ProjectEnv[%s] = %q, want %q", k, env[k], want)
		}
	}
	if _, ok := env["OWN_ONLY"]; ok {
		t.Error("a process's own variable leaked into the project's environment")
	}

	// And the whole of it, in the order a process sees it.
	full := cfg.ProcessEnv(cfg.Process("alpha"))
	for k, want := range map[string]string{
		"SHARED":        "from-process",
		"FILE_ONLY":     "1",
		"COMPUTED_ONLY": "42",
		"OWN_FILE_ONLY": "1",
		"OWN_ONLY":      "1",
	} {
		if full[k] != want {
			t.Errorf("ProcessEnv[%s] = %q, want %q", k, full[k], want)
		}
	}
	if _, ok := full["WRITTEN_ONLY"]; !ok {
		t.Error("the project's own variables did not reach the process")
	}
}

// TestEnvCmdsAreNotRunByLoading: a status command loads a catalog, and a
// checkout's YAML must not be able to run anything while somebody is asking
// what is up.
func TestEnvCmdsAreNotRunByLoading(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	cfg, _ := loadInRepo(t, map[string]string{
		CatalogFile: `version: 2
env_cmds:
  RAN: "touch ` + marker + `; echo yes"
processes:
  alpha:
    port: none
`,
	})

	if cfg.EnvCmdValues() != nil {
		t.Error("loading a catalog ran its env_cmds")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("loading a catalog ran a command from it")
	}
}

func TestNoEnvCmdsIsNotAnError(t *testing.T) {
	cfg, _ := loadInRepo(t, map[string]string{
		CatalogFile: "version: 2\nprocesses:\n  alpha:\n    port: none\n",
	})
	values, errs := cfg.RunEnvCmds(context.Background())
	if values != nil || errs != nil {
		t.Errorf("RunEnvCmds with nothing declared = (%v, %v)", values, errs)
	}
	if cfg.ProjectEnv() != nil {
		t.Error("a catalog with no environment produced one")
	}
}
