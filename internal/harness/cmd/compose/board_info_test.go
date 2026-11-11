// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

// loadCatalog loads a catalog in a throwaway checkout, the way every command
// does, so that the information pane is read off something real.
func loadCatalog(t *testing.T, body string) *svc.Config {
	t.Helper()
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, svc.CatalogFile), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := svc.Load(svc.LoadOptions{Repo: repo, HomeDir: dir, WorkDir: repo, Stderr: &strings.Builder{}})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return cfg
}

func infoValues(cfg *svc.Config, name string) map[string]string {
	out := map[string]string{}
	for _, line := range boardInfo(cfg, "test", name) {
		out[line.Label] = line.Value
	}
	return out
}

// TestTheInfoPaneReadsAProcessWithNothingInIt: the common case, and the one that
// crashed when it was written — every optional part of a process has to be
// checked for being absent, and this is the process that has none of them.
func TestTheInfoPaneReadsAProcessWithNothingInIt(t *testing.T) {
	cfg := loadCatalog(t, "version: 2\nprocesses:\n  plain:\n    port: none\n")

	info := infoValues(cfg, "plain")
	if info["重启策略"] != svc.RestartNo {
		t.Errorf("restart policy = %q, want %q", info["重启策略"], svc.RestartNo)
	}
	if !strings.HasPrefix(info["端口"], "none") {
		t.Errorf("port = %q, want it to say the process does not listen", info["端口"])
	}
	if _, ok := info["计划"]; ok {
		t.Error("a process with no schedule has a schedule line")
	}
	if _, ok := info["监听"]; ok {
		t.Error("a process with no watch has a watch line")
	}
	if _, ok := info["等待"]; ok {
		t.Error("a process with no dependencies has a wait line")
	}
	if !strings.Contains(info["日志"], filepath.Join("test", "plain.log")) {
		t.Errorf("log path = %q, want the namespace and the name", info["日志"])
	}
}

// TestTheInfoPaneReadsAProcessWithEverything: the other end, so that the lines
// that only appear when something is configured are covered too.
func TestTheInfoPaneReadsAProcessWithEverything(t *testing.T) {
	cfg := loadCatalog(t, `version: 2
processes:
  db:
    port: none
    group: [core, data]
  full:
    port: none
    group: [core]
    description: 一个什么都有了的进程
    schedule:
      cron: "0 9 * * *"
      timezone: Asia/Shanghai
    watch:
      watch: ["configs/*.yaml"]
    depends_on:
      db: {condition: process_healthy}
`)

	info := infoValues(cfg, "full")
	if info["描述"] != "一个什么都有了的进程" {
		t.Errorf("description = %q", info["描述"])
	}
	if !strings.Contains(info["计划"], "0 9 * * *") || !strings.Contains(info["计划"], "Asia/Shanghai") {
		t.Errorf("schedule = %q", info["计划"])
	}
	if !strings.Contains(info["监听"], "configs/*.yaml") {
		t.Errorf("watch = %q", info["监听"])
	}
	// The condition is shown as the catalogue writes it: what is waited for and
	// how, which is what a reader checking a startup order is looking at.
	if !strings.Contains(info["等待"], "db") || !strings.Contains(info["等待"], "healthy") {
		t.Errorf("wait = %q, want the process and the condition", info["等待"])
	}
	if info["分组"] != "core" {
		t.Errorf("groups = %q", info["分组"])
	}
}

// TestTheInfoPaneSaysWhereAPortCameFrom: the number and where it came from are
// different facts, and the interesting case is the one where nothing configured
// it — the number is a default the service knows nothing about.
func TestTheInfoPaneSaysWhereAPortCameFrom(t *testing.T) {
	cfg := loadCatalog(t, "version: 2\nprocesses:\n  agent:\n")

	info := infoValues(cfg, "agent")
	if !strings.Contains(info["端口"], "mesh.http-addr") {
		t.Errorf("port = %q, want it to name the key it was read from", info["端口"])
	}
	// The built-in catalog gives agent a fallback, and its config file is not
	// there, so the number shown is the fallback rather than anything read.
	if !strings.Contains(info["端口"], "8188") {
		t.Errorf("port = %q, want the fallback the built-in catalog names", info["端口"])
	}
}

// TestTheInfoPaneSaysNothingAboutAProcessItDoesNotKnow: a name that is not in
// the catalog is an empty pane rather than a panic.
func TestTheInfoPaneSaysNothingAboutAProcessItDoesNotKnow(t *testing.T) {
	cfg := loadCatalog(t, "version: 2\nprocesses:\n  plain:\n    port: none\n")
	if got := boardInfo(cfg, "test", "nosuch"); len(got) != 0 {
		t.Errorf("boardInfo(nosuch) = %+v, want nothing", got)
	}
}

// TestTheGraphPaneIsTheCatalogsOwnShape: what the tree pane draws comes from the
// catalog's dependencies, in the order the supervisor would start them.
func TestTheGraphPaneIsTheCatalogsOwnShape(t *testing.T) {
	cfg := loadCatalog(t, `version: 2
processes:
  db:
    port: none
  api:
    port: none
    depends_on:
      db: {condition: process_started}
  web:
    port: none
    depends_on:
      api: {condition: process_started}
`)

	nodes := boardGraph(cfg, []string{"db", "api", "web"}, "onex", false)
	if len(nodes) != 3 {
		t.Fatalf("got %d nodes, want 3: %+v", len(nodes), nodes)
	}
	if nodes[0].Name != "db" {
		t.Errorf("the graph starts with %s, want the process nothing waits for", nodes[0].Name)
	}
	for _, n := range nodes {
		switch n.Name {
		case "api":
			if len(n.Waits) != 1 || n.Waits[0] != "db" {
				t.Errorf("api waits for %v, want db", n.Waits)
			}
		case "db":
			if len(n.Waits) != 0 {
				t.Errorf("db waits for %v, want nothing", n.Waits)
			}
		}
	}
}
