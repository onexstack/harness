// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// writeFile creates path and its parents, and returns path.
func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// loadTest builds a catalog from a repo file and a home file, both optional.
func loadTest(t *testing.T, repoYAML, homeYAML string) (*Config, string) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	if repoYAML != "" {
		writeFile(t, filepath.Join(repo, CatalogFile), repoYAML)
	}
	if homeYAML != "" {
		writeFile(t, filepath.Join(home, HomeConfigFile), homeYAML)
	}

	var stderr bytes.Buffer
	cfg, err := Load(LoadOptions{Repo: repo, HomeDir: home, WorkDir: repo, Stderr: &stderr})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg, stderr.String()
}

const minimalRepo = "version: 1\n"

func TestConventionsApplyToUnlistedServices(t *testing.T) {
	cfg, _ := loadTest(t, minimalRepo, "")

	apiserver := []string{"iam", "content", "market", "community", "notify", "media", "appcenter", "miniblog", "agent"}
	for _, name := range apiserver {
		p := cfg.Process(name)
		if p == nil {
			t.Fatalf("%s: missing from the catalog", name)
		}
		if want := "ox-" + name + "-apiserver"; p.Bin != want {
			t.Errorf("%s: bin = %q, want %q", name, p.Bin, want)
		}
		if p.Port != defaultPortKey {
			t.Errorf("%s: port = %q, want %q", name, p.Port, defaultPortKey)
		}
		if p.ReadinessProbe.Kind() != ProbeHTTPGet {
			t.Fatalf("%s: readiness = %q, want %q", name, p.ReadinessProbe.Kind(), ProbeHTTPGet)
		}
		if got := p.ReadinessProbe.HTTPGet.Path; got != defaultHealthPath {
			t.Errorf("%s: readiness path = %q, want %q", name, got, defaultHealthPath)
		}
	}
}

func TestConventionsAreOverriddenByBuiltinExceptions(t *testing.T) {
	cfg, _ := loadTest(t, minimalRepo, "")

	cases := []struct {
		svc      string
		bin      string
		port     string
		probe    string
		readyLog bool
	}{
		{"mqserver", "ox-mqserver", "obs.bind-address", ProbeHTTPGet, false},
		{"fake-wechatpay", "ox-fake-wechatpay", "listen", ProbeTCP, false},
		{"jobserver", "ox-jobserver", "watch.healthz-addr", "", true},
	}
	for _, c := range cases {
		p := cfg.Process(c.svc)
		if p.Bin != c.bin || p.Port != c.port || p.ReadinessProbe.Kind() != c.probe {
			t.Errorf("%s: got bin=%q port=%q probe=%q; want %q %q %q",
				c.svc, p.Bin, p.Port, p.ReadinessProbe.Kind(), c.bin, c.port, c.probe)
		}
		if got := p.ReadyLogLine != ""; got != c.readyLog {
			t.Errorf("%s: ready_log_line set = %v, want %v", c.svc, got, c.readyLog)
		}
	}
	if got := cfg.TermTimeout(Jobserver); got != 30 {
		t.Errorf("jobserver term timeout = %d, want 30", got)
	}
	if got := cfg.TermTimeout("iam"); got != 20 {
		t.Errorf("iam term timeout = %d, want 20", got)
	}
}

func TestHomeConfigOverridesPerKey(t *testing.T) {
	cfg, _ := loadTest(t, minimalRepo, `service:
  log_dir: /tmp/from-home
  overrides:
    jobserver:
      stop:
        lease_wait: 99
`)

	if cfg.LogDir != "/tmp/from-home" {
		t.Errorf("log_dir = %q, want /tmp/from-home", cfg.LogDir)
	}
	// Deep merge: the sibling key survives the override.
	if got := cfg.LeaseWait(Jobserver); got != 99 {
		t.Errorf("lease_wait = %d, want 99", got)
	}
	if cfg.Process(Jobserver).ReadyLogLine == "" {
		t.Error("ready_log_line was lost by the per-key merge")
	}
}

func TestRepoConfigOverridesBuiltinAndHomeOverridesRepo(t *testing.T) {
	cfg, _ := loadTest(t,
		"version: 1\nlog_dir: /tmp/from-repo\nbin_dir: /tmp/bin-from-repo\n",
		"service:\n  bin_dir: /tmp/bin-from-home\n")

	if cfg.LogDir != "/tmp/from-repo" {
		t.Errorf("log_dir = %q, want the repo's", cfg.LogDir)
	}
	if cfg.BinDir != "/tmp/bin-from-home" {
		t.Errorf("bin_dir = %q, want the home's", cfg.BinDir)
	}
}

func TestServiceListIsReplacedNotMerged(t *testing.T) {
	cfg, _ := loadTest(t, minimalRepo, "service:\n  services: [iam, agent]\n")

	got := cfg.Names()
	if len(got) != 2 || got[0] != "iam" || got[1] != "agent" {
		t.Fatalf("services = %v, want [iam agent]", got)
	}
	// The built-in exceptions for services that are no longer selected are
	// dropped without a warning: narrowing the list is the ordinary way to run
	// a subset.
	if cfg.Has("jobserver") {
		t.Error("jobserver should not be in a two-service catalog")
	}
}

func TestUnknownServiceInOverridesWarns(t *testing.T) {
	_, stderr := loadTest(t, minimalRepo, "service:\n  overrides:\n    nosuchservice:\n      bin: x\n")
	if !strings.Contains(stderr, "nosuchservice") {
		t.Errorf("expected a warning naming the unknown override, got %q", stderr)
	}
}

func TestIncompleteOverrideForABuiltinIsNotAWarning(t *testing.T) {
	cfg, stderr := loadTest(t, "version: 1\nservices: [iam, jobserver]\n", "")
	// The one line of stderr is about the file's schema, not about the
	// description: listing a service and describing none of it is complete, and
	// the built-in catalog supplies the rest.
	if !strings.Contains(stderr, "schema v1") {
		t.Errorf("expected the schema notice, got %q", stderr)
	}
	if n := strings.Count(strings.TrimSpace(stderr), "\n"); n != 0 {
		t.Errorf("expected one line of stderr, got %d: %q", n+1, stderr)
	}
	if !cfg.Has(Jobserver) {
		t.Error("jobserver should still be catalogued")
	}
}

func TestUnknownFieldWarnsButStillLoads(t *testing.T) {
	cfg, stderr := loadTest(t, "version: 1\nlog_dirr: /tmp/typo\n", "")
	if !strings.Contains(stderr, "log_dirr") {
		t.Errorf("expected a warning about the unknown field, got %q", stderr)
	}
	if cfg == nil || len(cfg.Names()) == 0 {
		t.Error("a misspelled key must not stop the catalog from loading")
	}
}

func TestMalformedRepoConfigIsAnError(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "repo", CatalogFile), "services: [iam\n")
	_, err := Load(LoadOptions{Repo: filepath.Join(root, "repo"), HomeDir: root, Stderr: &bytes.Buffer{}})
	if err == nil {
		t.Fatal("expected an error for a malformed catalog")
	}
}

func TestRepoRootIsFoundByWalkingUp(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "checkout")
	writeFile(t, filepath.Join(repo, "scripts", "restart-onex.sh"), "#!/bin/sh\n")
	deep := filepath.Join(repo, "internal", "some", "package")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(LoadOptions{HomeDir: root, WorkDir: deep, Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RepoRoot() != repo {
		t.Errorf("repo root = %q, want %q", cfg.RepoRoot(), repo)
	}
}

func TestMissingRepoIsANamedError(t *testing.T) {
	root := t.TempDir()
	_, err := Load(LoadOptions{HomeDir: root, WorkDir: root, Stderr: &bytes.Buffer{}})
	if err == nil {
		t.Fatal("expected an error when no checkout can be found")
	}
	if !strings.Contains(err.Error(), "--namespace") {
		t.Errorf("the error should say how to fix it, got %v", err)
	}
}

func TestACheckoutWithNoCatalogSaysWhichDefaultsItIsRunning(t *testing.T) {
	// A root with no catalog of its own runs the built-in defaults, and the
	// built-in defaults happen to be the onex checkout's twelve services — which
	// is why a mis-resolved root looks exactly like a working one until a build
	// fails. One line at load time is the whole difference.
	root := t.TempDir()
	home := filepath.Join(root, "home")
	repo := filepath.Join(root, "repo")
	writeFile(t, filepath.Join(repo, "scripts", "restart-onex.sh"), "#!/bin/sh\n")

	var stderr bytes.Buffer
	if _, err := Load(LoadOptions{Repo: repo, HomeDir: home, WorkDir: repo, Stderr: &stderr}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !strings.Contains(stderr.String(), "running the built-in defaults") {
		t.Errorf("a checkout with no catalog loaded silently: %q", stderr.String())
	}

	// A catalog of its own is not worth a word.
	writeFile(t, filepath.Join(repo, CatalogFile), minimalRepo)
	stderr.Reset()
	if _, err := Load(LoadOptions{Repo: repo, HomeDir: home, WorkDir: repo, Stderr: &stderr}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if strings.Contains(stderr.String(), "built-in defaults") {
		t.Errorf("a checkout with a catalog was warned about: %q", stderr.String())
	}
}

func TestANamespaceValueIsANameOrAPath(t *testing.T) {
	// A bare word is a name; only a value written as a path is a path. The order
	// is the whole point: this used to try the value as a directory first, and
	// `-n onex` run from a directory holding a subdirectory called onex resolved
	// to that subdirectory. In the onex checkout that subdirectory is the Helm
	// chart, and a chart is not a checkout: the build directory follows the
	// resolved root, so make ran where there is no Makefile.
	root := t.TempDir()
	home := filepath.Join(root, "home")
	checkout := filepath.Join(root, "src", "onex")
	writeFile(t, filepath.Join(checkout, CatalogFile), minimalRepo)
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	Register(home, checkout, io.Discard)

	// The trap: a directory of the same name under the working directory.
	work := filepath.Join(root, "work", "charts")
	trap := filepath.Join(work, "onex")
	writeFile(t, filepath.Join(trap, "Chart.yaml"), "apiVersion: v2\n")

	var said bytes.Buffer
	if got := locateRepo("onex", work, home, &said); !sameDir(got, checkout) {
		t.Errorf("locateRepo(onex) = %s, want the registered namespace %s", got, checkout)
	}
	if !strings.Contains(said.String(), trap) {
		t.Errorf("the directory it is not went unmentioned: %q", said.String())
	}

	// The same name answered by the same directory says nothing: from the
	// checkout's own parent, a bare word is that checkout and there is nothing to
	// distinguish it from.
	said.Reset()
	if got := locateRepo("onex", filepath.Dir(checkout), home, &said); !sameDir(got, checkout) {
		t.Errorf("locateRepo(onex) from its parent = %s, want %s", got, checkout)
	}
	if said.Len() != 0 {
		t.Errorf("a name that resolves to the directory it sits in complained: %q", said.String())
	}

	// Written as a path, it is the directory — whether or not there is anything
	// there, which is what keeps a typo a late error about a checkout rather than
	// an early one about a namespace.
	for _, tc := range []struct{ value, want string }{
		{"./onex", trap},
		{".", work},
		{filepath.Join(root, "src"), filepath.Join(root, "src")},
		{"~/src/onex", filepath.Join(home, "src", "onex")},
		{"beta", filepath.Join(work, "beta")},
	} {
		said.Reset()
		if got := locateRepo(tc.value, work, home, &said); !sameDir(got, tc.want) {
			t.Errorf("locateRepo(%q) = %s, want %s", tc.value, got, tc.want)
		}
	}
}

// sameDir compares two roots the way a caller does: identity is the symlink-free
// form (store.NamespaceKey), because /var and /private/var are one directory on
// macOS and only one of the two spellings can be the registered path.
func sameDir(a, b string) bool { return store.NamespaceKey(a) == store.NamespaceKey(b) }

func TestExplicitConfigWinsOverEverything(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	writeFile(t, filepath.Join(home, HomeConfigFile), "service:\n  log_dir: /tmp/from-home\n")
	explicit := writeFile(t, filepath.Join(root, "explicit.yaml"), "version: 1\nlog_dir: /tmp/from-explicit\n")

	cfg, err := Load(LoadOptions{
		Repo: root, Explicit: explicit, HomeDir: home, WorkDir: root, Stderr: &bytes.Buffer{},
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.LogDir != "/tmp/from-explicit" {
		t.Errorf("log_dir = %q, want the explicit file's", cfg.LogDir)
	}
}

func TestEnvOverridesConfig(t *testing.T) {
	t.Setenv("ONEX_LOG_DIR", "/tmp/from-env")
	t.Setenv("ONEX_TERM_TIMEOUT", "7")

	cfg, _ := loadTest(t, minimalRepo, "")
	if cfg.LogDir != "/tmp/from-env" {
		t.Errorf("log_dir = %q, want the environment's", cfg.LogDir)
	}
	if cfg.Timeouts.Term != 7 {
		t.Errorf("term timeout = %d, want 7", cfg.Timeouts.Term)
	}
}

func TestResolveDefaultsToEverythingAndRejectsUnknownNames(t *testing.T) {
	cfg, _ := loadTest(t, minimalRepo, "")

	all, err := cfg.Resolve(nil)
	if err != nil {
		t.Fatalf("Resolve(nil): %v", err)
	}
	if len(all) != len(cfg.Names()) {
		t.Errorf("Resolve(nil) = %d services, want all %d", len(all), len(cfg.Names()))
	}

	if _, err := cfg.Resolve([]string{"iam", "nosuch"}); err == nil {
		t.Error("expected an error for an unknown service name")
	}
}

// TestAllIsNotAServiceName is the removal of a second spelling. "all" used to
// mean every service in this catalog, which is one letter and one dash away from
// -a/--all meaning every namespace — and the two differ by how much of the
// machine they touch, so they must not share a word.
func TestAllIsNotAServiceName(t *testing.T) {
	cfg, _ := loadTest(t, minimalRepo, "")

	for _, names := range [][]string{{"all"}, {"iam", "all"}} {
		got, err := cfg.Resolve(names)
		if err == nil {
			t.Errorf("Resolve(%v) = %v, want an error: \"all\" is not a service name", names, got)
			continue
		}
		if !errors.Is(err, ErrBadCatalog) {
			t.Errorf("Resolve(%v) = %v, want ErrBadCatalog", names, err)
		}
	}
}

func TestStartAndStopOrdering(t *testing.T) {
	cfg, _ := loadTest(t, minimalRepo, "")
	all := cfg.Names()

	start := cfg.StartNames(all)
	if start[len(start)-1] != Jobserver {
		t.Errorf("start order ends with %q, want jobserver last", start[len(start)-1])
	}
	stop := cfg.StopNames(all)
	if stop[0] != Jobserver {
		t.Errorf("stop order starts with %q, want jobserver first", stop[0])
	}
	if len(start) != len(all) || len(stop) != len(all) {
		t.Errorf("ordering dropped or duplicated services: start=%d stop=%d all=%d", len(start), len(stop), len(all))
	}
}

func TestBuildCommandPutsEveryTargetInOneInvocation(t *testing.T) {
	cfg, _ := loadTest(t, minimalRepo, "")
	cfg.GOOS, cfg.GOARCH = "darwin", "arm64"

	if got := cfg.BuildTarget("iam"); got != "build.darwin_arm64.ox-iam-apiserver" {
		t.Errorf("build target = %q", got)
	}
	_, argv := cfg.BuildCommand([]string{"iam", "agent"})
	want := []string{"make", "build.darwin_arm64.ox-iam-apiserver", "build.darwin_arm64.ox-agent-apiserver"}
	if strings.Join(argv, " ") != strings.Join(want, " ") {
		t.Errorf("build argv = %v, want %v", argv, want)
	}
}

func TestConfigPathPrefersTheMachinesOwnCopy(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	localDir := filepath.Join(root, "live")
	writeFile(t, filepath.Join(repo, CatalogFile), "version: 1\nconfig_dir: "+localDir+"\n")

	cfg, err := Load(LoadOptions{Repo: repo, HomeDir: root, WorkDir: repo, Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Nothing local yet: the committed copy is the fallback.
	if got, want := cfg.ConfigPath("iam"), filepath.Join(repo, "configs", "ox-iam-apiserver.yaml"); got != want {
		t.Errorf("ConfigPath = %q, want the committed %q", got, want)
	}

	local := writeFile(t, filepath.Join(localDir, "ox-iam-apiserver.yaml"), "mesh:\n  http-addr: 0.0.0.0:8180\n")
	if got := cfg.ConfigPath("iam"); got != local {
		t.Errorf("ConfigPath = %q, want the machine's own copy %q", got, local)
	}
}
