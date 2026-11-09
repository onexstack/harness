// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"strings"
	"testing"
)

func TestContradictionsInACatalogAreRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{
			// N replicas share one config file, so they would read the same port
			// out of it and race for it. A replicated process has to pick its own.
			"replicas with a port",
			"    replicas: 3\n    port: mesh.http-addr\n",
			"replicas",
		},
		{
			// Two readiness answers need a rule for disagreeing, and there is no
			// such rule that is not a preference.
			"two readiness signals",
			"    readiness_probe:\n      tcp: {}\n    ready_log_line: \"up\"\n",
			"readiness",
		},
		{
			"a probe with no check",
			"    readiness_probe:\n      period_seconds: 5\n",
			"no check",
		},
		{
			"an unknown restart policy",
			"    restart: sometimes\n",
			"restart",
		},
		{
			"an unknown liveness action",
			"    liveness_action: panic\n",
			"liveness_action",
		},
		{
			"a signal this cannot send",
			"    shutdown:\n      signal: SIGPIZZA\n",
			"signal",
		},
		{
			"a schedule with two clocks",
			"    schedule:\n      cron: \"0 3 * * *\"\n      interval: 30m\n",
			"both",
		},
		{
			"a schedule with none",
			"    schedule:\n      concurrency: forbid\n",
			"either cron or interval",
		},
		{
			// "restart when it crashes" and "run on a timer" are two answers to
			// when this runs.
			"a scheduled process that also restarts always",
			"    schedule:\n      interval: 30m\n    restart: always\n",
			"timer",
		},
		{
			"a watch with nothing to watch",
			"    watch:\n      ignore: [\"**/*.tmp\"]\n",
			"no files",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := loadError(t, "version: 2\nprocesses:\n  a:\n"+tc.body)
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestACatalogCanSaySeveralThingsAreWrongAtOnce(t *testing.T) {
	// All at once rather than the first: the alternative is a user fixing one
	// line, re-running, and being told about the next one.
	err := loadError(t, `version: 2
processes:
  a:
    restart: sometimes
  b:
    liveness_action: panic
`)
	for _, want := range []string{"a", "b", "restart", "liveness_action"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestGroupsSelectProcesses(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  iam:
    group: [core]
  web:
    group: [core, edge]
  worker:
    group: [jobs]
  alone:
`, "")

	if got := cfg.Groups(); !equalStrings(got, []string{"core", "edge", "jobs"}) {
		t.Errorf("Groups = %v, want [core edge jobs]", got)
	}
	// An absent filter and an empty one mean the same thing: everything.
	for _, name := range cfg.Names() {
		if !cfg.InGroups(name, nil) {
			t.Errorf("%s is excluded by an empty filter", name)
		}
	}
	if !cfg.InGroups("web", []string{"edge"}) {
		t.Error("web should be in edge")
	}
	if cfg.InGroups("worker", []string{"core"}) {
		t.Error("worker should not be in core")
	}
	if cfg.InGroups("alone", []string{"core"}) {
		t.Error("a process in no group should match no group")
	}
}

func TestAProcessWithNoReadinessSignalIsReadyWhenItStarts(t *testing.T) {
	// A one-shot has nothing to ask, and inventing a check for it would invent
	// a way for it to fail.
	cfg, _ := loadTest(t, `version: 2
processes:
  migrate:
    port: none
`, "")
	if got := cfg.Process("migrate").ReadinessProbe; got != nil {
		t.Errorf("readiness = %+v, want none", got)
	}
}
