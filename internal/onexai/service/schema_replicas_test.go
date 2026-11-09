// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestReplicasBecomeProcesses: the whole of the design. A replica is not a kind
// of process — it is three entries that are identical but for a number, so
// everything downstream sees ordinary processes.
func TestReplicasBecomeProcesses(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  worker:
    port: none
    replicas: 3
  api:
    port: none
`, "")

	if cfg.Process("worker") != nil {
		t.Error("the base name is still a process of its own")
	}
	want := []string{"worker-000", "worker-001", "worker-002"}
	if got := cfg.ReplicasOf("worker"); !equalStrings(got, want) {
		t.Errorf("ReplicasOf(worker) = %v, want %v", got, want)
	}
	// In declaration order, where the base name was: an order is a decision, and
	// expanding a name should not move it.
	if got := cfg.Names(); !equalStrings(got, []string{"worker-000", "worker-001", "worker-002", "api"}) {
		t.Errorf("Names() = %v", got)
	}
	// And each copy knows which one it is, twice over: once for a template and
	// once for the environment.
	for i, name := range want {
		p := cfg.Process(name)
		if p == nil {
			t.Fatalf("%s is not a process", name)
		}
		if p.Replicas != 1 {
			t.Errorf("%s: replicas = %d on the copy itself", name, p.Replicas)
		}
		num, total, ok := ReplicaVars(p)
		if !ok || num != i || total != 3 {
			t.Errorf("%s: ReplicaVars = (%d, %d, %v), want (%d, 3, true)", name, num, total, ok, i)
		}
	}
	if _, _, ok := ReplicaVars(cfg.Process("api")); ok {
		t.Error("a process that is not a replica has a replica number")
	}
}

// TestABaseNameStillMeansEveryCopy: `compose start worker` meant the worker before
// there were replicas. It has to keep meaning that, or every script and every
// person's fingers would be wrong.
func TestABaseNameStillMeansEveryCopy(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  worker:
    port: none
    replicas: 2
  api:
    port: none
`, "")

	if !cfg.Has("worker") {
		t.Error("Has(worker) = false: the base name no longer names anything")
	}
	got, err := cfg.Resolve([]string{"worker"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if want := []string{"worker-000", "worker-001"}; !equalStrings(got, want) {
		t.Errorf("Resolve(worker) = %v, want %v", got, want)
	}
	// Naming one copy is still allowed, and it is that one copy.
	one, err := cfg.Resolve([]string{"worker-001"})
	if err != nil {
		t.Fatalf("Resolve(worker-001): %v", err)
	}
	if want := []string{"worker-001"}; !equalStrings(one, want) {
		t.Errorf("Resolve(worker-001) = %v, want %v", one, want)
	}
	// Both together resolve once each, not twice.
	both, err := cfg.Resolve([]string{"worker", "worker-000"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if want := []string{"worker-000", "worker-001"}; !equalStrings(both, want) {
		t.Errorf("Resolve(worker, worker-000) = %v, want %v", both, want)
	}
	if got := cfg.Replicated(); !equalStrings(got, []string{"worker"}) {
		t.Errorf("Replicated() = %v", got)
	}
}

// TestWhatACopyCanSayAboutItself: the number reaches a command line, a working
// directory and a log path through the same `vars` mechanism as anything else,
// and it reaches the environment too — which is how a service that reads no
// template at all still knows which copy it is.
func TestWhatACopyCanSayAboutItself(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  worker:
    port: none
    replicas: 2
    command: "work --shard {{.replica}}/{{.replicas}}"
    working_dir: "/tmp/shard-{{.replica}}"
    log_location: "logs/worker-{{.replica}}.log"
`, "")

	for i, name := range []string{"worker-000", "worker-001"} {
		p := cfg.Process(name)
		if want := "work --shard " + itoa(i) + "/2"; p.Command != want {
			t.Errorf("%s: command = %q, want %q", name, p.Command, want)
		}
		if want := "/tmp/shard-" + itoa(i); p.WorkingDir != want {
			t.Errorf("%s: working_dir = %q, want %q", name, p.WorkingDir, want)
		}
		if want := cfg.RepoRoot() + "/logs/worker-" + itoa(i) + ".log"; cfg.LogPath("ns", name) != want {
			t.Errorf("%s: log path = %q, want %q", name, cfg.LogPath("ns", name), want)
		}
		env := cfg.ProcessEnv(p)
		if env["ONEX_REPLICA_NUM"] != itoa(i) || env["ONEX_REPLICAS"] != "2" {
			t.Errorf("%s: environment says %v", name, env)
		}
	}
}

// TestADependencyOnAGroupIsADependencyOnEachCopy: a dependent needs all three
// copies up, not an abstraction of them — and the expansion is what makes the
// graph say so rather than a rule in the engine.
func TestADependencyOnAGroupIsADependencyOnEachCopy(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  db:
    port: none
    replicas: 3
  api:
    port: none
    depends_on:
      db: {condition: process_healthy}
`, "")

	deps := cfg.Process("api").DependsOn
	want := []string{"db-000", "db-001", "db-002"}
	if len(deps) != len(want) {
		t.Fatalf("api depends on %d processes, want %d: %v", len(deps), len(want), deps)
	}
	for _, name := range want {
		edge := deps[name]
		if edge == nil {
			t.Fatalf("api does not depend on %s: %v", name, deps)
		}
		// The condition is the one that was written, repeated per copy.
		if edge.Condition != CondHealthy {
			t.Errorf("%s: condition = %q, want %q", name, edge.Condition, CondHealthy)
		}
	}
}

// TestTheShapeOfANameIsFixed: the number is padded so that a listing sorts the
// way a person reads it, and a name is a name — it appears in log paths, in
// `ls`, and in what somebody types back.
func TestTheShapeOfANameIsFixed(t *testing.T) {
	if got, want := ReplicaName("worker", 0, 3), "worker-000"; got != want {
		t.Errorf("ReplicaName(worker, 0, 3) = %q, want %q", got, want)
	}
	if got, want := ReplicaName("worker", 11, 12), "worker-011"; got != want {
		t.Errorf("ReplicaName(worker, 11, 12) = %q, want %q", got, want)
	}
	// The padding is one width for the whole group, so that a listing sorts the
	// way a person reads it — and it grows rather than wrapping at a thousand,
	// because 1000 replicas is a silly number and a name collision is a worse
	// one.
	if got, want := ReplicaName("w", 999, 1000), "w-999"; got != want {
		t.Errorf("ReplicaName(w, 999, 1000) = %q, want %q", got, want)
	}
	if got, want := ReplicaName("w", 0, 1001), "w-0000"; got != want {
		t.Errorf("ReplicaName(w, 0, 1001) = %q, want %q", got, want)
	}
	if got, want := ReplicaName("w", 1000, 1001), "w-1000"; got != want {
		t.Errorf("ReplicaName(w, 1000, 1001) = %q, want %q", got, want)
	}
}

// TestWhatACopyCannotBe is the other half: the settings that cannot mean
// anything for a process that exists several times over, refused where a reader
// can act on them rather than discovered as two services fighting over a port.
func TestWhatACopyCannotBe(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "a port",
			body: "    port: mesh.http-addr\n    replicas: 2\n",
			want: "port",
		},
		{
			name: "silence about the port",
			body: "    replicas: 2\n",
			// Silence is the one answer that is certainly wrong: the convention
			// hands a listening process a port key.
			want: "port",
		},
		{
			name: "a schedule",
			body: "    port: none\n    replicas: 2\n    schedule:\n      interval: 1m\n",
			want: "schedule",
		},
		{
			name: "a watch",
			body: "    port: none\n    replicas: 2\n    watch:\n      watch: [\"*.go\"]\n",
			want: "watch",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadTestErr(t, "version: 2\nprocesses:\n  worker:\n"+tc.body)
			if err == nil {
				t.Fatalf("a replicated process with %s was accepted", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

// TestACopyCannotDependOnItsOwnGroup: every copy would be waiting for the others.
func TestACopyCannotDependOnItsOwnGroup(t *testing.T) {
	_, err := loadTestErr(t, `version: 2
processes:
  worker:
    port: none
    replicas: 2
    depends_on:
      worker: {condition: process_started}
`)
	if err == nil {
		t.Fatal("a replicated process depending on its own group was accepted")
	}
	if !strings.Contains(err.Error(), "worker") {
		t.Errorf("error = %v, want it to name the group", err)
	}
}

// TestACopyCanBeAddressedByName: an edge written to one copy is left alone,
// which is how a catalog says "wait for that one" on purpose.
func TestACopyCanBeAddressedByName(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  db:
    port: none
    replicas: 3
  api:
    port: none
    depends_on:
      db-001: {condition: process_started}
`, "")

	deps := cfg.Process("api").DependsOn
	if len(deps) != 1 || deps["db-001"] == nil {
		t.Fatalf("api depends on %v, want just db-001", deps)
	}
}

// loadWithScale loads a catalog with the replica counts a run asked for.
func loadWithScale(t *testing.T, repoYAML string, scale map[string]int) (*Config, error) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	writeFile(t, filepath.Join(repo, CatalogFile), repoYAML)
	return Load(LoadOptions{Repo: repo, HomeDir: root, WorkDir: repo, Stderr: &bytes.Buffer{}, Scale: scale})
}

// TestScaleOverridesTheCountForThisRun: --scale is a property of the run and not
// of the catalog, which is what makes it safe: nothing is written, and the next
// run without the flag runs what the file says.
func TestScaleOverridesTheCountForThisRun(t *testing.T) {
	const catalog = `version: 2
processes:
  worker:
    port: none
    replicas: 2
  api:
    port: none
`

	cfg, err := loadWithScale(t, catalog, map[string]int{"worker": 4})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := len(cfg.ReplicasOf("worker")); got != 4 {
		t.Errorf("worker ran %d times, want 4", got)
	}
	// Scaling a process that declares none: the flag is what makes it replicated
	// for this run, and the same rules apply to it.
	if _, err := loadWithScale(t, catalog, map[string]int{"api": 3}); err != nil {
		t.Errorf("scaling a single process was refused: %v", err)
	}
	// Including the rules it cannot satisfy.
	_, err = loadWithScale(t, `version: 2
processes:
  db:
    port: mesh.http-addr
`, map[string]int{"db": 3})
	if err == nil {
		t.Error("scaling a listening process was accepted")
	} else if !strings.Contains(err.Error(), "port") {
		t.Errorf("error = %v, want it to mention the port", err)
	}
	// And a run cannot have none of something.
	if _, err := loadWithScale(t, catalog, map[string]int{"worker": 0}); err == nil {
		t.Error("--scale worker=0 was accepted")
	}
}

// TestOneReplicaIsNotAReplica: `replicas: 1` and saying nothing are the same
// catalog, and neither should rename anything or give a service a number it
// does not need.
func TestOneReplicaIsNotAReplica(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  api:
    port: none
    replicas: 1
`, "")

	if !cfg.Has("api") || cfg.Process("api") == nil {
		t.Fatal("replicas: 1 renamed the process")
	}
	if got := cfg.ReplicasOf("api"); !equalStrings(got, []string{"api"}) {
		t.Errorf("ReplicasOf(api) = %v", got)
	}
	if _, _, ok := ReplicaVars(cfg.Process("api")); ok {
		t.Error("a single replica was given a replica number")
	}
}

func itoa(i int) string { return strconv.Itoa(i) }
