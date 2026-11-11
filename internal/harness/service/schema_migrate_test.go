// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// v1WithProse is a schema-1 catalog of the shape the real ones are: mostly
// explanation, with the entries saying only what differs from the conventions.
const v1WithProse = `version: 1

# Why this checkout runs these five and not the built-in twelve: the rest live
# in another repository and are started from there.
services:
  - widget
  - gadget
  - jobserver

# This checkout keeps its configuration somewhere else.
config_dir: ~/.harness

overrides:
  # Its observability server owns the listener, not the mesh.
  gadget:
    bin: ox-gadget
    port: obs.bind-address

  # A fixture with no health endpoint at all, so a listener is all there is.
  widget:
    port: listen
    health:
      mode: port

  # Its /healthz answers before it holds its lease, so the log line is the gate.
  jobserver:
    bin: ox-jobserver
    port: watch.healthz-addr
    health:
      require_log: "Successfully started watch server"
    stop:
      term_timeout: 30
      lease_wait: 12
    start:
      args: ["--extra"]
      env:
        LOG_LEVEL: debug
`

// v1CatalogIn repo writes the prose catalog as a checkout's own file.
func v1CatalogIn(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, CatalogFile), v1WithProse)
	return dir
}

func loadCheckout(t *testing.T, dir string) *Config {
	t.Helper()
	cfg, err := Load(LoadOptions{Repo: dir, HomeDir: dir, WorkDir: dir, Stderr: io.Discard})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg
}

// TestAMigratedCatalogMeansTheSameThing is the whole contract of the migration:
// the file changes shape, and nothing it says changes meaning.
func TestAMigratedCatalogMeansTheSameThing(t *testing.T) {
	dir := v1CatalogIn(t)
	before := loadCheckout(t, dir)

	res, err := MigrateV1(filepath.Join(dir, CatalogFile), false)
	if err != nil {
		t.Fatalf("MigrateV1: %v", err)
	}
	if res.From != 1 || res.To != 2 {
		t.Errorf("migrated %d -> %d, want 1 -> 2", res.From, res.To)
	}
	if res.Backup == "" {
		t.Error("no backup was taken")
	}
	if _, err := os.Stat(res.Backup); err != nil {
		t.Errorf("the backup is not there: %v", err)
	}

	after := loadCheckout(t, dir)
	if !equalStrings(before.Names(), after.Names()) {
		t.Fatalf("names: before %v, after %v", before.Names(), after.Names())
	}
	for _, name := range before.Names() {
		b, a := before.Process(name), after.Process(name)
		switch {
		case b.Bin != a.Bin:
			t.Errorf("%s bin: %q -> %q", name, b.Bin, a.Bin)
		case b.Port != a.Port:
			t.Errorf("%s port: %q -> %q", name, b.Port, a.Port)
		case b.ReadyLogLine != a.ReadyLogLine:
			t.Errorf("%s ready_log_line: %q -> %q", name, b.ReadyLogLine, a.ReadyLogLine)
		case b.ReadinessProbe.Kind() != a.ReadinessProbe.Kind():
			t.Errorf("%s readiness: %q -> %q", name, b.ReadinessProbe.Kind(), a.ReadinessProbe.Kind())
		case fmt.Sprint(b.Args) != fmt.Sprint(a.Args):
			t.Errorf("%s args: %v -> %v", name, b.Args, a.Args)
		case fmt.Sprint(b.Env) != fmt.Sprint(a.Env):
			t.Errorf("%s env: %v -> %v", name, b.Env, a.Env)
		}
		if before.TermTimeout(name) != after.TermTimeout(name) {
			t.Errorf("%s term timeout: %d -> %d", name, before.TermTimeout(name), after.TermTimeout(name))
		}
		if before.LeaseWait(name) != after.LeaseWait(name) {
			t.Errorf("%s lease wait: %d -> %d", name, before.LeaseWait(name), after.LeaseWait(name))
		}
	}
	if before.ConfigDir != after.ConfigDir {
		t.Errorf("config_dir: %q -> %q", before.ConfigDir, after.ConfigDir)
	}
}

// TestTheMigrationKeepsTheProse is why it works on the tree rather than on a
// map: the comments are the part of one of these files a reader learns from,
// and a migration that cost a file its documentation is one nobody runs.
func TestTheMigrationKeepsTheProse(t *testing.T) {
	dir := v1CatalogIn(t)
	res, err := MigrateV1(filepath.Join(dir, CatalogFile), true)
	if err != nil {
		t.Fatalf("MigrateV1: %v", err)
	}

	// Compared as a set rather than in order: the processes come out in the
	// order the old `services:` list declared them, so an override's comment
	// moves with the service it explains. What must not happen is one of them
	// being dropped — which is the failure this test exists for.
	want := map[string]int{}
	for _, line := range commentLines(v1WithProse) {
		want[line]++
	}
	for _, line := range commentLines(res.Text) {
		want[line]--
		if want[line] < 0 {
			t.Errorf("the rewrite has a comment the original did not: %q", line)
		}
	}
	for line, missing := range want {
		if missing > 0 {
			t.Errorf("the rewrite lost %d copies of %q:\n%s", missing, line, res.Text)
		}
	}
}

// TestTheMigrationSaysWhatItDid is what a reader reviews: the shape of the
// change, in the file, without having to diff two documents.
func TestTheMigrationSaysWhatItDid(t *testing.T) {
	dir := v1CatalogIn(t)
	res, err := MigrateV1(filepath.Join(dir, CatalogFile), true)
	if err != nil {
		t.Fatalf("MigrateV1: %v", err)
	}

	for _, want := range []string{
		"version: 2",
		"start_order:",
		"processes:",
		"readiness_probe:",
		"ready_log_line:",
		"shutdown:",
		"timeout_seconds: 30",
		"lease:",
		"wait_seconds: 12",
		"--extra",
		"LOG_LEVEL: debug",
	} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("the rewrite does not contain %q:\n%s", want, res.Text)
		}
	}
	if strings.Contains(res.Text, "overrides:") {
		t.Errorf("overrides survived the rewrite:\n%s", res.Text)
	}
	if strings.Contains(res.Text, "services:") {
		t.Errorf("services survived the rewrite:\n%s", res.Text)
	}
}

func TestADryRunWritesNothing(t *testing.T) {
	dir := v1CatalogIn(t)
	path := filepath.Join(dir, CatalogFile)

	res, err := MigrateV1(path, true)
	if err != nil {
		t.Fatalf("MigrateV1: %v", err)
	}
	if res.Text == "" {
		t.Error("a dry run produced no text, so there is nothing to review")
	}
	if res.Backup != "" {
		t.Error("a dry run took a backup")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != v1WithProse {
		t.Error("a dry run wrote to the file")
	}
}

func TestMigratingAFileThatIsAlreadyCurrentSaysSo(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, CatalogFile), "version: 2\nprocesses:\n  widget:\n    port: none\n")

	_, err := MigrateV1(filepath.Join(dir, CatalogFile), false)
	if err == nil {
		t.Fatal("migrating a current file succeeded")
	}
	if !strings.Contains(err.Error(), "already schema 2") {
		t.Errorf("error = %v, want it to say there is nothing to do", err)
	}
}

// commentLines is every line that is a comment, in order and without the
// leading whitespace, so that re-indentation is not counted as a change to the
// prose.
func commentLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}
