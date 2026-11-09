// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"strings"
	"testing"
)

// The two spellings of one catalog. Every assertion below is that they resolve
// to the same thing, which is the whole contract of reading the old schema.
const (
	catalogV1 = `version: 1
services:
  - iam
  - agent
  - jobserver
overrides:
  agent:
    bin: oai-agent-apiserver
    port: insecure.addr
  jobserver:
    bin: oai-jobserver
    port: watch.healthz-addr
    health:
      require_log: "Successfully started watch server"
    stop:
      term_timeout: 25
      lease_wait: 9
`

	catalogV2 = `version: 2
processes:
  iam:
  agent:
    bin: oai-agent-apiserver
    port: insecure.addr
  jobserver:
    bin: oai-jobserver
    port: watch.healthz-addr
    ready_log_line: "Successfully started watch server"
    shutdown:
      timeout_seconds: 25
    lease:
      wait_seconds: 9
`
)

// TestTheOldSpellingAndTheNewOneResolveAlike is the backward-compatibility
// contract in one test: a checkout that has not been migrated must behave
// exactly like one that has.
func TestTheOldSpellingAndTheNewOneResolveAlike(t *testing.T) {
	old, oldStderr := loadTest(t, catalogV1, "")
	now, nowStderr := loadTest(t, catalogV2, "")

	if !equalStrings(old.Names(), now.Names()) {
		t.Fatalf("order: old = %v, new = %v", old.Names(), now.Names())
	}
	if !equalStrings(old.Names(), []string{"iam", "agent", "jobserver"}) {
		t.Errorf("names = %v, want the declaration order", old.Names())
	}
	for _, name := range old.Names() {
		o, n := old.Process(name), now.Process(name)
		if o.Bin != n.Bin || o.Port != n.Port {
			t.Errorf("%s: old bin/port = %q/%q, new = %q/%q", name, o.Bin, o.Port, n.Bin, n.Port)
		}
		if o.ReadyLogLine != n.ReadyLogLine {
			t.Errorf("%s: ready_log_line old = %q, new = %q", name, o.ReadyLogLine, n.ReadyLogLine)
		}
		if o.ReadinessProbe.Kind() != n.ReadinessProbe.Kind() {
			t.Errorf("%s: readiness old = %q, new = %q",
				name, o.ReadinessProbe.Kind(), n.ReadinessProbe.Kind())
		}
		if old.TermTimeout(name) != now.TermTimeout(name) {
			t.Errorf("%s: term timeout old = %d, new = %d", name, old.TermTimeout(name), now.TermTimeout(name))
		}
		if old.LeaseWait(name) != now.LeaseWait(name) {
			t.Errorf("%s: lease wait old = %d, new = %d", name, old.LeaseWait(name), now.LeaseWait(name))
		}
	}

	// The one line the old file earns is the notice about its schema. It is not
	// a complaint about the catalog, which read correctly.
	if !strings.Contains(oldStderr, "schema v1") {
		t.Errorf("the old file was not reported: %q", oldStderr)
	}
	if nowStderr != "" {
		t.Errorf("the new file was reported: %q", nowStderr)
	}
}

func TestOldHealthModesBecomeProbes(t *testing.T) {
	cfg, _ := loadTest(t, `version: 1
services:
  - listens-only
  - odd-path
overrides:
  listens-only:
    port: listen
    health:
      mode: port
  odd-path:
    health:
      path: /livez
`, "")

	if got := cfg.Process("listens-only").ReadinessProbe.Kind(); got != ProbeTCP {
		t.Errorf("mode port became %q, want %q", got, ProbeTCP)
	}
	p := cfg.Process("odd-path").ReadinessProbe
	if p.Kind() != ProbeHTTPGet || p.HTTPGet.Path != "/livez" {
		t.Errorf("a non-default path became %+v, want http_get /livez", p)
	}
	// A health spec that says nothing beyond the default is left out of the
	// rewrite entirely: the convention supplies it, so the file keeps saying
	// only what it said.
	plain, _ := loadTest(t, "version: 1\nservices:\n  - iam\n", "")
	if got := plain.Process("iam").ReadinessProbe.HTTPGet.Path; got != defaultHealthPath {
		t.Errorf("default path = %q, want %q", got, defaultHealthPath)
	}
}

func TestOldStartSpecBecomesTheProcessItself(t *testing.T) {
	cfg, _ := loadTest(t, `version: 1
services:
  - agent
overrides:
  agent:
    start:
      args: ["--extra"]
      env:
        LOG_LEVEL: debug
`, "")
	p := cfg.Process("agent")
	if !equalStrings(p.Args, []string{"--extra"}) {
		t.Errorf("args = %v, want [--extra]", p.Args)
	}
	if p.Env["LOG_LEVEL"] != "debug" {
		t.Errorf("env = %v, want LOG_LEVEL=debug", p.Env)
	}
}

// TestAHomeLayerWithOnlyOverridesAdjustsRatherThanSelects: the machine-local
// override that names no services at all is the most common one there is, and
// it must adjust a service without deciding that it is the only one.
func TestAHomeLayerWithOnlyOverridesAdjustsRatherThanSelects(t *testing.T) {
	cfg, _ := loadTest(t,
		"version: 1\nservices: [iam, agent, jobserver]\n",
		`service:
  overrides:
    jobserver:
      stop:
        lease_wait: 99
`)
	// The home layer names no services, so it selects none: the repo layer's
	// list — and its order — is what runs. A layer that only adjusts things must
	// not decide which things there are.
	if !equalStrings(cfg.Names(), []string{"iam", "agent", "jobserver"}) {
		t.Errorf("names = %v, want the repo layer's list", cfg.Names())
	}
	if got := cfg.LeaseWait(Jobserver); got != 99 {
		t.Errorf("lease wait = %d, want 99 from the home layer", got)
	}
}

func TestAnEmptyBodyInheritsTheBuiltInDescription(t *testing.T) {
	// `mqserver:` with nothing under it is the ordinary way to say "and this
	// one"; it must inherit the built-in exception rather than erase it. The
	// same shape as the old schema's bare `services:` list.
	cfg, _ := loadTest(t, "version: 2\nprocesses:\n  mqserver:\n  fake-wechatpay:\n", "")
	if got := cfg.Process("mqserver").Bin; got != "ox-mqserver" {
		t.Errorf("mqserver bin = %q, want the built-in's ox-mqserver", got)
	}
	if got := cfg.Process("fake-wechatpay").ReadinessProbe.Kind(); got != ProbeTCP {
		t.Errorf("fake-wechatpay readiness = %q, want %q", got, ProbeTCP)
	}
}
