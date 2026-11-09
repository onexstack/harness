// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortOfReadsTheDottedPath(t *testing.T) {
	cases := []struct {
		name    string
		port    string
		config  string
		want    int
		wantErr bool
	}{
		{
			name:   "apiserver mesh.http-addr",
			port:   "mesh.http-addr",
			config: "mesh:\n  http-addr: 0.0.0.0:8180\n",
			want:   8180,
		},
		{
			name:   "trailing comment",
			port:   "mesh.http-addr",
			config: "mesh:\n  http-addr: 0.0.0.0:8181   # the mesh listener\n",
			want:   8181,
		},
		{
			name:   "quoted value",
			port:   "mesh.http-addr",
			config: "mesh:\n  http-addr: \"127.0.0.1:8182\"\n",
			want:   8182,
		},
		{
			name:   "bare port number",
			port:   "listen",
			config: "listen: 8199\n",
			want:   8199,
		},
		{
			name:   "root-level listen",
			port:   "listen",
			config: "listen: 127.0.0.1:8199\nother: x\n",
			want:   8199,
		},
		{
			name:   "mqserver obs.bind-address",
			port:   "obs.bind-address",
			config: "obs:\n  bind-address: 0.0.0.0:6669\n",
			want:   6669,
		},
		{
			name:   "jobserver watch.healthz-addr",
			port:   "watch.healthz-addr",
			config: "watch:\n  healthz-addr: 0.0.0.0:8881\n  metrics-addr: 0.0.0.0:5555\n",
			want:   8881,
		},
		{
			// The old parser had to be block-aware for exactly this: postgres
			// and redis have addresses of their own, and a whole-file grep
			// would return whichever came first.
			name:   "a sibling address is not mistaken for the port",
			port:   "mesh.http-addr",
			config: "postgres:\n  addr: 1.2.3.4:5432\nmesh:\n  http-addr: 0.0.0.0:8180\nredis:\n  addr: 5.6.7.8:6379\n",
			want:   8180,
		},
		{
			name:   "a deeeper key of the same name must not win",
			port:   "mesh.http-addr",
			config: "mesh:\n  http-addr: 0.0.0.0:8180\nother:\n  mesh:\n    http-addr: 0.0.0.0:9999\n",
			want:   8180,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			repo := filepath.Join(root, "repo")
			live := filepath.Join(root, "live")
			writeFile(t, filepath.Join(repo, CatalogFile),
				"version: 1\nconfig_dir: "+live+"\nservices: [probe]\noverrides:\n  probe:\n    bin: ox-probe-apiserver\n    port: "+c.port+"\n")
			writeFile(t, filepath.Join(live, "ox-probe-apiserver.yaml"), c.config)

			cfg, err := Load(LoadOptions{Repo: repo, HomeDir: root, WorkDir: repo, Stderr: &bytes.Buffer{}})
			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			got, err := cfg.PortOf("probe")
			if c.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got port %d", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("PortOf: %v", err)
			}
			if got != c.want {
				t.Errorf("port = %d, want %d", got, c.want)
			}
		})
	}
}

func TestTheBuiltInPortIsNamedAndNotAnnounced(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	// The catalog points at a config directory that does not exist.
	writeFile(t, filepath.Join(repo, CatalogFile),
		"version: 1\nconfig_dir: "+filepath.Join(root, "nowhere")+"\nservices: [iam]\n")

	var stderr bytes.Buffer
	cfg, err := Load(LoadOptions{Repo: repo, HomeDir: root, WorkDir: repo, Stderr: &stderr})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	got, source, err := cfg.ResolvePort("iam")
	if err != nil {
		t.Fatalf("an unreadable config must not stop us stopping a process: %v", err)
	}
	if got != 8180 {
		t.Errorf("port = %d, want the built-in fallback 8180", got)
	}
	// The number says nothing about where the service listens, and the answer
	// says so. A caller about to report it can then say so too, which is what
	// STATE's noport does.
	if source != PortSourceDefault {
		t.Errorf("source = %q, want %q", source, PortSourceDefault)
	}
	// And it is no longer announced: the fact has a column now, and a warning
	// repeated on every command is how a reader learns to skip warnings. The
	// one line that is there is about the fixture's file being written in the
	// old schema, which is a thing to act on once rather than a fact to re-read.
	if got := stderr.String(); !strings.Contains(got, "schema v1") || strings.Count(strings.TrimSpace(got), "\n") != 0 {
		t.Errorf("unexpected stderr: %q", got)
	}

	// PortOf is the answer for a caller about to act, and it is the same number.
	if p, err := cfg.PortOf("iam"); err != nil || p != 8180 {
		t.Errorf("PortOf = (%d, %v), want (8180, nil)", p, err)
	}
}

func TestAReadableConfigDoesNotClaimTheDefault(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	cfgDir := filepath.Join(root, "configs")
	writeFile(t, filepath.Join(cfgDir, "ox-iam-apiserver.yaml"), "mesh:\n  http-addr: 127.0.0.1:18180\n")
	writeFile(t, filepath.Join(repo, CatalogFile),
		"version: 1\nconfig_dir: "+cfgDir+"\nservices: [iam]\n")

	cfg, err := Load(LoadOptions{Repo: repo, HomeDir: root, WorkDir: repo, Stderr: io.Discard})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	port, source, err := cfg.ResolvePort("iam")
	if err != nil {
		t.Fatal(err)
	}
	if port != 18180 || source != PortSourceConfig {
		t.Errorf("ResolvePort = (%d, %q), want (18180, config)", port, source)
	}
}

func TestParseAddrPort(t *testing.T) {
	ok := map[string]int{
		"0.0.0.0:8180":   8180,
		":8180":          8180,
		"127.0.0.1:8199": 8199,
		"[::1]:8080":     8080,
		" 0.0.0.0:80 ":   80,
	}
	for in, want := range ok {
		got, err := ParseAddrPort(in)
		if err != nil || got != want {
			t.Errorf("ParseAddrPort(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "8180", "0.0.0.0:", "0.0.0.0:abc", "0.0.0.0:0", "0.0.0.0:99999"} {
		if got, err := ParseAddrPort(bad); err == nil {
			t.Errorf("ParseAddrPort(%q) = %d, want an error", bad, got)
		}
	}
}
