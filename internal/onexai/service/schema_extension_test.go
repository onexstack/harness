// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"strings"
	"testing"
)

// TestExtensionKeysSurviveTheLoad: a catalog is read by more than this program —
// an editor, a generator, whoever wrote the note — and a key that belongs to one
// of them has to survive being loaded here.
func TestExtensionKeysSurviveTheLoad(t *testing.T) {
	cfg, stderr := loadTest(t, `version: 2
x-generated-by: "harness compose init"
processes:
  alpha:
    port: none
    x-owner: platform
`, "")

	if got := cfg.Extensions["x-generated-by"]; got != "harness compose init" {
		t.Errorf("project extension = %v", got)
	}
	if got := cfg.Process("alpha").Extensions["x-owner"]; got != "platform" {
		t.Errorf("process extension = %v", got)
	}
	if strings.Contains(stderr, "unknown field") {
		t.Errorf("an x- key was reported as unknown:\n%s", stderr)
	}
}

// TestAnythingElseIsStillReported: the prefix is what keeps an inline map from
// becoming a hiding place. A misspelling has to be a line of stderr rather than a
// service that quietly kept its old behaviour, and that warning has to name the
// field.
func TestAnythingElseIsStillReported(t *testing.T) {
	cfg, stderr := loadTest(t, `version: 2
procesess:
  alpha: {}
processes:
  alpha:
    port: none
    descripton: "a typo"
`, "")

	if !strings.Contains(stderr, `"procesess"`) {
		t.Errorf("the top-level typo was not reported:\n%s", stderr)
	}
	if !strings.Contains(stderr, "processes.alpha") || !strings.Contains(stderr, `"descripton"`) {
		t.Errorf("the process-level typo was not reported:\n%s", stderr)
	}
	// Reported and dropped, not kept: an inline map that silently held them
	// would make the warning the only trace they ever existed.
	if _, ok := cfg.Extensions["procesess"]; ok {
		t.Error("an unknown key was kept as an extension")
	}
	if _, ok := cfg.Process("alpha").Extensions["descripton"]; ok {
		t.Error("a misspelled field was kept as an extension")
	}
	if cfg.Process("alpha").Description != "" {
		t.Error("the typo was somehow read as the description")
	}
}

// TestATemplateMayCarryExtensions: templates go through the same decode, so a
// note attached to a shared fragment has to behave like one attached to a
// process rather than being reported as a typo.
func TestATemplateMayCarryExtensions(t *testing.T) {
	cfg, stderr := loadTest(t, `version: 2
templates:
  base:
    x-note: shared
    port: none
processes:
  alpha:
    extends: base
`, "")

	if got := cfg.Templates["base"].Extensions["x-note"]; got != "shared" {
		t.Errorf("template extension = %v", got)
	}
	if strings.Contains(stderr, "unknown field") {
		t.Errorf("a template's x- key was reported as unknown:\n%s", stderr)
	}
}

// TestDescribeIsTheCatalogAndNotAGuess: the sentence comes from the file or it
// does not exist. Inventing one from the service's name would be this program
// stating a fact it made up.
func TestDescribeIsTheCatalogAndNotAGuess(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  alpha:
    port: none
    description: "What alpha is, in one sentence."
  beta:
    port: none
`, "")

	if got := cfg.Describe("alpha"); got != "What alpha is, in one sentence." {
		t.Errorf("Describe(alpha) = %q", got)
	}
	if got := cfg.Describe("beta"); got != "" {
		t.Errorf("Describe(beta) = %q, want nothing", got)
	}
	if got := cfg.Describe("nosuch"); got != "" {
		t.Errorf("Describe(nosuch) = %q, want nothing", got)
	}
}

// TestADescriptionIsTemplated: a description is text a person reads, and
// `vars` exists so that a catalog can spell a machine-specific value once —
// which includes saying which machine this is in the sentence itself.
func TestADescriptionIsTemplated(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
vars:
  host: dev-01
processes:
  alpha:
    port: none
    description: "alpha, as it runs on {{.host}}"
`, "")

	if got := cfg.Describe("alpha"); got != "alpha, as it runs on dev-01" {
		t.Errorf("Describe(alpha) = %q", got)
	}
}
