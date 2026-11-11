// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// loadTestErr is loadTest for the cases where failing to load *is* the
// expectation.
func loadTestErr(t *testing.T, repoYAML string) (*Config, error) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	writeFile(t, filepath.Join(repo, CatalogFile), repoYAML)
	return Load(LoadOptions{Repo: repo, HomeDir: root, WorkDir: repo, Stderr: &bytes.Buffer{}})
}

// TestTemplatesRenderTheFieldsThatNameSomething: `vars` exists so that a
// catalog can spell a value that varies by machine once. The fields it reaches
// are the ones a variable is *for* — where a thing lives and what it is called.
func TestTemplatesRenderTheFieldsThatNameSomething(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
vars:
  root: /tmp/demo
processes:
  alpha:
    port: none
    vars:
      who: alpha
    command: "run --home {{.root}}/{{.who}}"
    working_dir: "{{.root}}/{{.who}}"
    description: "the {{.who}} service"
    log_location: "{{.root}}/logs"
    env:
      HOME_DIR: "{{.root}}"
    readiness_probe:
      exec:
        command: "test -d {{.root}}"
      period_seconds: 1
`, "")

	p := cfg.Process("alpha")
	if want := "run --home /tmp/demo/alpha"; p.Command != want {
		t.Errorf("command = %q, want %q", p.Command, want)
	}
	if want := "/tmp/demo/alpha"; p.WorkingDir != want {
		t.Errorf("working_dir = %q, want %q", p.WorkingDir, want)
	}
	if want := "the alpha service"; p.Description != want {
		t.Errorf("description = %q, want %q", p.Description, want)
	}
	if want := "/tmp/demo/logs"; p.LogLocation != want {
		t.Errorf("log_location = %q, want %q", p.LogLocation, want)
	}
	if want := "/tmp/demo"; p.Env["HOME_DIR"] != want {
		t.Errorf("env HOME_DIR = %q, want %q", p.Env["HOME_DIR"], want)
	}
	if want := "test -d /tmp/demo"; p.ReadinessProbe.Exec.Command != want {
		t.Errorf("probe command = %q, want %q", p.ReadinessProbe.Exec.Command, want)
	}
}

// TestAProcessVariableBeatsTheProjectOne: the scope is the project's map with
// the process's own laid over it, so a process may refine what the project
// said without the project having to know it exists.
func TestAProcessVariableBeatsTheProjectOne(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
vars:
  port: 8080
processes:
  alpha:
    port: none
    vars:
      port: 9090
    command: "serve --port {{.port}}"
  beta:
    port: none
    command: "serve --port {{.port}}"
`, "")

	if want := "serve --port 9090"; cfg.Process("alpha").Command != want {
		t.Errorf("alpha command = %q, want %q", cfg.Process("alpha").Command, want)
	}
	if want := "serve --port 8080"; cfg.Process("beta").Command != want {
		t.Errorf("beta command = %q, want %q", cfg.Process("beta").Command, want)
	}
}

// TestTemplatesDoNotReachTheOtherFields: the line is drawn at what a variable
// is for. `args`, `ready_log_line`, `shutdown.*` and `watch.paths` are decided
// by the catalog and are not a machine's to spell — so their braces survive
// untouched, which is also what a catalog with shell syntax in them needs.
func TestTemplatesDoNotReachTheOtherFields(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
vars:
  root: /tmp/demo
processes:
  alpha:
    port: none
    command: "echo one"
    args: ["--home", "{{.root}}"]
    ready_log_line: "listening on {{.root}}"
    shutdown:
      command: "quiesce {{.root}}"
    watch:
      watch: ["{{.root}}/*.go"]
`, "")

	p := cfg.Process("alpha")
	if want := []string{"--home", "{{.root}}"}; !equalStrings(p.Args, want) {
		t.Errorf("args = %v, want %v (not rendered)", p.Args, want)
	}
	if want := "listening on {{.root}}"; p.ReadyLogLine != want {
		t.Errorf("ready_log_line = %q, want %v (not rendered)", p.ReadyLogLine, want)
	}
	if want := "quiesce {{.root}}"; p.Shutdown.Command != want {
		t.Errorf("shutdown.command = %q, want %v (not rendered)", p.Shutdown.Command, want)
	}
	if want := []string{"{{.root}}/*.go"}; !equalStrings(p.Watch.Paths, want) {
		t.Errorf("watch = %v, want %v (not rendered)", p.Watch.Paths, want)
	}
}

// TestATemplateCanBeTurnedOffForTheCommandLine: `is_template_disabled` says
// exactly what it does. A command line is the one field whose own shell syntax
// collides with a template's braces, so it is the one field that can opt out.
func TestATemplateCanBeTurnedOffForTheCommandLine(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
vars:
  root: /tmp/demo
processes:
  alpha:
    port: none
    is_template_disabled: true
    command: "awk '{{literal}}' {{.root}}"
    working_dir: "{{.root}}"
`, "")

	p := cfg.Process("alpha")
	if want := "awk '{{literal}}' {{.root}}"; p.Command != want {
		t.Errorf("command = %q, want %v (left alone)", p.Command, want)
	}
	// The switch is about the command line, so the rest still renders.
	if want := "/tmp/demo"; p.WorkingDir != want {
		t.Errorf("working_dir = %q, want %q (still rendered)", p.WorkingDir, want)
	}
}

// TestABrokenTemplateFailsTheLoad: a template that does not parse is a mistake
// in the catalog, and the one moment it can be reported is while the catalog is
// being read. Deferring it to launch would make it a service that will not
// start, with nothing to say for itself.
func TestABrokenTemplateFailsTheLoad(t *testing.T) {
	_, err := loadTestErr(t, `version: 2
processes:
  alpha:
    port: none
    command: "run {{.root"
`)
	if err == nil {
		t.Fatal("a template that does not parse was accepted")
	}
	if !strings.Contains(err.Error(), "alpha.command") {
		t.Errorf("error = %v, want it to name the field", err)
	}
}

// TestAnUnknownVariableIsLoud: text/template renders a missing key as
// "<no value>". That is the right default here — a path with it in it is a
// mistake somebody notices, and a path silently missing a segment is not.
func TestAnUnknownVariableIsLoud(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  alpha:
    port: none
    command: "run {{.nope}}"
`, "")
	if got := cfg.Process("alpha").Command; got != "run <no value>" {
		t.Errorf("command = %q, want the <no value> marker", got)
	}
}

// TestTheSandboxIsTheAbsenceOfAFuncMap: no function is registered, so a
// template cannot read a file, run a program or reach the environment. The text
// comes from a checkout, which is a thing somebody clones and runs.
func TestTheSandboxIsTheAbsenceOfAFuncMap(t *testing.T) {
	for _, s := range []string{
		`{{readFile "/etc/passwd"}}`,
		`{{exec "id"}}`,
		`{{env "HOME"}}`,
	} {
		if _, err := renderVars(nil, s); err == nil {
			t.Errorf("%s: rendered, want a parse error", s)
		}
	}
}

// TestAValueWithoutBracesIsNeverParsed: the fast path is not only an
// optimisation. A path that happens to contain a brace is data, and handing it
// to the template parser would turn a legal filename into a load failure.
func TestAValueWithoutBracesIsNeverParsed(t *testing.T) {
	for _, s := range []string{"/tmp/a}b", "/tmp/{not a template", `echo "}"`} {
		got, err := renderVars(nil, s)
		if err != nil {
			t.Errorf("%q: %v, want it passed through", s, err)
		}
		if got != s {
			t.Errorf("renderVars(%q) = %q, want itself", s, got)
		}
	}
}

// TestTemplatesRunAfterVariableExpansion: `${VAR}` is the spelling for
// environment values and `{{.var}}` for the catalog's own, and a catalog is
// allowed to use both — a template variable standing for something ${VAR}
// supplied. That only works in one order: expansion first, rendering over the
// result.
func TestTemplatesRunAfterVariableExpansion(t *testing.T) {
	t.Setenv("HARNESS_TEST_TEMPLATE_ROOT", "/tmp/from-env")
	cfg, _ := loadTest(t, `version: 2
processes:
  alpha:
    port: none
    command: "run --home {{.root}}"
    vars:
      root: "${HARNESS_TEST_TEMPLATE_ROOT}"
`, "")

	if want := "run --home /tmp/from-env"; cfg.Process("alpha").Command != want {
		t.Errorf("command = %q, want %q", cfg.Process("alpha").Command, want)
	}
}

func TestRenderVarsUsesTheGivenMap(t *testing.T) {
	got, err := renderVars(map[string]string{"a": "one", "b": "two"}, "{{.a}}-{{.b}}")
	if err != nil {
		t.Fatalf("renderVars: %v", err)
	}
	if got != "one-two" {
		t.Errorf("renderVars = %q, want %q", got, "one-two")
	}
}

func TestRenderVarsFailsAtExecution(t *testing.T) {
	// `index` with a wrong arity parses and then fails while running.
	if _, err := renderVars(nil, `{{index}}`); err == nil {
		t.Error("a template that fails to execute was accepted")
	}
}
