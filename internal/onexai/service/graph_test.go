// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func graphOf(t *testing.T, repoYAML string) (*Config, *Graph) {
	t.Helper()
	cfg, _ := loadTest(t, repoYAML, "")
	g, err := cfg.BuildGraph(cfg.Names())
	if err != nil {
		t.Fatalf("BuildGraph: %v", err)
	}
	return cfg, g
}

func TestTopoOrderIsTheDeclarationOrderWithoutDependencies(t *testing.T) {
	// The property that keeps the schema change from being a behaviour change:
	// a catalog that says nothing about dependencies starts in the order it was
	// written, which is the order `services:` used to be read in.
	_, g := graphOf(t, `version: 2
processes:
  iam:
  content:
  agent:
  jobserver:
`)
	want := []string{"iam", "content", "agent", "jobserver"}
	if got := g.TopoOrder(); !equalStrings(got, want) {
		t.Errorf("TopoOrder = %v, want %v", got, want)
	}
}

func TestTopoOrderPutsDependenciesFirst(t *testing.T) {
	_, g := graphOf(t, `version: 2
processes:
  web:
    depends_on:
      db:
        condition: process_healthy
  db:
  worker:
    depends_on:
      db:
        condition: process_started
`)
	// db has nothing before it; web is declared before worker, so among the two
	// that are ready at the same moment the declaration order decides.
	want := []string{"db", "web", "worker"}
	if got := g.TopoOrder(); !equalStrings(got, want) {
		t.Errorf("TopoOrder = %v, want %v", got, want)
	}
}

func TestDependenciesOutsideTheSelectionAreIgnored(t *testing.T) {
	// Running one service of a checkout is the ordinary way to work on it, and
	// "agent needs iam" is not a reason to refuse that.
	cfg, _ := loadTest(t, `version: 2
processes:
  iam:
  agent:
    depends_on:
      iam:
        condition: process_healthy
`, "")
	g, err := cfg.BuildGraph([]string{"agent"})
	if err != nil {
		t.Fatalf("BuildGraph: %v", err)
	}
	if got := g.TopoOrder(); !equalStrings(got, []string{"agent"}) {
		t.Errorf("TopoOrder = %v, want [agent]", got)
	}
	if len(g.Dependencies("agent")) != 0 {
		t.Errorf("Dependencies = %v, want none outside the selection", g.Dependencies("agent"))
	}
}

// loadError loads a catalog that is expected not to load, and returns why.
func loadError(t *testing.T, repoYAML string) error {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	writeFile(t, filepath.Join(repo, CatalogFile), repoYAML)
	_, err := Load(LoadOptions{
		Repo: repo, HomeDir: filepath.Join(root, "home"), WorkDir: repo, Stderr: io.Discard,
	})
	if err == nil {
		t.Fatal("Load accepted the catalog")
	}
	return err
}

func TestACycleIsReportedWithItsMembers(t *testing.T) {
	// A cycle is refused at load, not at start: a catalog that cannot be ordered
	// cannot answer even "what is in it" honestly.
	err := loadError(t, `version: 2
processes:
  a:
    depends_on:
      b: {}
  b:
    depends_on:
      c: {}
  c:
    depends_on:
      a: {}
`)
	// Naming the members is the point: "there is a cycle" leaves a reader
	// looking through the file for it.
	for _, want := range []string{"a", "b", "c"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

func TestASelfDependencyIsRefused(t *testing.T) {
	err := loadError(t, `version: 2
processes:
  a:
    depends_on:
      a: {}
`)
	if !strings.Contains(err.Error(), "itself") {
		t.Errorf("error = %q, want one about depending on itself", err)
	}
}

func TestAnUnknownConditionIsRefused(t *testing.T) {
	err := loadError(t, `version: 2
processes:
  a:
    depends_on:
      b:
        condition: process_miraculous
  b:
`)
	if !strings.Contains(err.Error(), "process_miraculous") {
		t.Errorf("error = %q, want it to name the condition", err)
	}
}

func TestDependsOnAnUnknownProcessIsRefused(t *testing.T) {
	err := loadError(t, `version: 2
processes:
  a:
    depends_on:
      nosuchservice: {}
`)
	if !strings.Contains(err.Error(), "nosuchservice") {
		t.Errorf("error = %q, want it to name the process a depends on", err)
	}
}

func TestDependentsIsTransitiveAndOrdered(t *testing.T) {
	_, g := graphOf(t, `version: 2
processes:
  db:
  api:
    depends_on:
      db: {}
  web:
    depends_on:
      db: {}
  console:
    depends_on:
      api: {}
`)
	// The order matters: a file change that restarts db has to restart what was
	// built on it in an order where the thing below comes first.
	want := []string{"api", "web", "console"}
	if got := g.Dependents("db"); !equalStrings(got, want) {
		t.Errorf("Dependents(db) = %v, want %v", got, want)
	}
	if got := g.Dependents("console"); len(got) != 0 {
		t.Errorf("Dependents(console) = %v, want none", got)
	}
}

func TestConditionDefaultsToStarted(t *testing.T) {
	cfg, g := graphOf(t, `version: 2
processes:
  db:
  api:
    depends_on:
      db: {}
`)
	// The default is the one condition that asks nothing of the dependency,
	// which is what a bare `depends_on: {db: {}}` has to mean.
	if got := g.Condition(cfg, "api", "db"); got != CondStarted {
		t.Errorf("condition = %q, want %q", got, CondStarted)
	}
	if got := g.Condition(cfg, "db", "api"); got != CondStarted {
		t.Errorf("condition for a missing edge = %q, want %q", got, CondStarted)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
