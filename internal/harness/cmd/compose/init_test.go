// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

// installFakeAgent puts a `claude` on PATH that answers with the given text and
// nothing else. The real one is an agent; what this command needs from it is one
// line of stream-json, so that is what the test provides — the whole pipeline
// from the answer to the file on disk runs for real.
func installFakeAgent(t *testing.T, answer string) {
	t.Helper()
	bin := t.TempDir()
	line, err := json.Marshal(map[string]any{
		"type": "result", "result": answer, "is_error": false, "duration_ms": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s\\n' '" + strings.ReplaceAll(string(line), "'", `'\''`) + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// initFixture is a project with one service, a catalog already written by the
// agent and a config file whose port the preview should resolve.
func initFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "mesh:\n  http-addr: 127.0.0.1:19001\n"
	if err := os.WriteFile(filepath.Join(dir, "configs", "ox-alpha-apiserver.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	// The home catalog is a real one on a developer's machine; this test is
	// about the repository's, so the home directory is emptied of it.
	t.Setenv("HOME", t.TempDir())
	return dir
}

func runInitCmd(t *testing.T, o *Options) (string, string, error) {
	t.Helper()
	out, errOut := &strings.Builder{}, &strings.Builder{}
	o.streams = genericiooptions.IOStreams{Out: out, ErrOut: errOut}
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	err := runInit(cmd, o)
	return out.String(), errOut.String(), err
}

const agentAnswer = "version: 2\nprocesses:\n  alpha:\n"

func TestInitWritesTheCatalogAndChecksIt(t *testing.T) {
	dir := initFixture(t)
	installFakeAgent(t, agentAnswer)

	out, _, err := runInitCmd(t, &Options{})
	if err != nil {
		t.Fatalf("init: %v", err)
	}

	written, err := os.ReadFile(filepath.Join(dir, svc.CatalogFile))
	if err != nil {
		t.Fatalf("the catalog was not written: %v", err)
	}
	if string(written) != agentAnswer {
		t.Errorf("wrote %q, want the agent's answer %q", written, agentAnswer)
	}
	// The preview is the point of reading it back: a catalog whose port keys do
	// not resolve is worth catching now, not at the first start.
	if !strings.Contains(out, "19001") {
		t.Errorf("the preview did not resolve the service's port:\n%s", out)
	}
}

func TestInitRefusesToOverwriteTheCatalog(t *testing.T) {
	dir := initFixture(t)
	installFakeAgent(t, agentAnswer)
	target := filepath.Join(dir, svc.CatalogFile)
	if err := os.WriteFile(target, []byte("version: 2\nprocesses:\n  ahmed:\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, err := runInitCmd(t, &Options{})
	if err == nil || !strings.Contains(err.Error(), "--overwrite") {
		t.Fatalf("init over an existing catalog: err = %v, want one that mentions --overwrite", err)
	}
	kept, _ := os.ReadFile(target)
	if !strings.Contains(string(kept), "ahmed") {
		t.Error("the existing catalog was changed by a run that was supposed to refuse")
	}
}

func TestInitOverwriteReplacesTheExistingCatalog(t *testing.T) {
	dir := initFixture(t)
	installFakeAgent(t, agentAnswer)

	_, _, err := runInitCmd(t, &Options{Overwrite: true})
	if err != nil {
		t.Fatalf("init --overwrite: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, svc.CatalogFile))
	if string(got) != agentAnswer {
		t.Errorf("--overwrite did not replace the catalog: %q", got)
	}
}

func TestInitDryRunWritesNothing(t *testing.T) {
	dir := initFixture(t)
	installFakeAgent(t, agentAnswer)

	out, _, err := runInitCmd(t, &Options{DryRun: true})
	if err != nil {
		t.Fatalf("init --dry-run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, svc.CatalogFile)); !os.IsNotExist(err) {
		t.Error("--dry-run wrote the catalog")
	}
	if !strings.Contains(out, "version: 2") {
		t.Errorf("--dry-run did not show what the agent produced:\n%s", out)
	}
}

func TestInitPrintPromptRunsNothing(t *testing.T) {
	dir := initFixture(t)

	out, _, err := runInitCmd(t, &Options{PromptOnly: true})
	if err != nil {
		t.Fatalf("init --print-prompt: %v", err)
	}
	if out != catalogPrompt {
		t.Error("--print-prompt printed something other than the prompt")
	}
	if _, err := os.Stat(filepath.Join(dir, svc.CatalogFile)); !os.IsNotExist(err) {
		t.Error("--print-prompt wrote a catalog")
	}
}

func TestInitRejectsAnAnswerThatIsNotACatalog(t *testing.T) {
	dir := initFixture(t)
	installFakeAgent(t, "here is the catalog you asked for:\n\n```yaml\nversion: 1\n```\n")

	_, _, err := runInitCmd(t, &Options{})
	if err == nil {
		t.Fatal("init accepted an answer that is not a catalog")
	}
	if _, statErr := os.Stat(filepath.Join(dir, svc.CatalogFile)); !os.IsNotExist(statErr) {
		t.Error("a rejected answer was still written")
	}
	// The error has to show what it rejected, or the fix is a guess.
	if !strings.Contains(err.Error(), "```yaml") {
		t.Errorf("the error does not show the answer it rejected:\n%v", err)
	}
}

func TestInitVerbSurface(t *testing.T) {
	init := findChild(t, buildTree(t), "init")
	for _, flag := range []string{"overwrite", "dry-run", "print-prompt"} {
		if init.Flags().Lookup(flag) == nil {
			t.Errorf("the init verb is missing --%s", flag)
		}
	}
	// It takes no service names, and it must not inherit the flags that only
	// make sense for acting on services. --force is on this list because in
	// this command group it means "take the port back", and a catalog file is
	// not a port: replacing one is --overwrite.
	for _, flag := range []string{"namespace", "service-config", "output", "action", "force"} {
		if init.Flags().Lookup(flag) != nil {
			t.Errorf("the init verb has --%s, which it does not use", flag)
		}
	}
}

func TestStripFences(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		// The trailing newline is newlineTerminated's business, not this one's.
		{"plain", "version: 1\n", "version: 1"},
		{"surrounding text", "  \n\nversion: 1\n\n  ", "version: 1"},
		{"fenced", "```\nversion: 1\n```", "version: 1"},
		{"fenced with a language", "```yaml\nversion: 1\n```", "version: 1"},
		{"fenced, with prose", "Here you go:\n```yaml\nversion: 1\n```", ""}, // the prose stays: the parse rejects it
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := string(stripFences(tc.in))
			if tc.want == "" {
				if got == "" {
					t.Error("stripFences dropped everything; it should only trim fences")
				}
				return
			}
			if got != tc.want {
				t.Errorf("stripFences(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidateCatalog(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		wantErr  string
	}{
		{"minimal", "version: 2\nprocesses:\n  iam:\n", ""},
		{"no processes", "version: 2\nprocesses: {}\n", "processes"},
		{"depends on nothing", "version: 2\nprocesses:\n  iam:\n    depends_on:\n      nope:\n        condition: process_started\n", "unknown process"},
		{"cycle", "version: 2\nprocesses:\n  a:\n    depends_on: {b: {}}\n  b:\n    depends_on: {a: {}}\n", "cycle"},
		{"unknown key", "version: 2\nprocesses:\n  iam:\n    bins: x\n", "field"},
		{"not yaml", "{{{\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := validateCatalog([]byte(tc.in))
			if tc.wantErr == "" {
				if strings.Contains(tc.name, "not yaml") {
					if err == nil {
						t.Error("validateCatalog accepted a document that is not YAML")
					}
					return
				}
				if err != nil {
					t.Errorf("validateCatalog(%q) = %v, want nil", tc.in, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("validateCatalog(%q) = %v, want an error mentioning %q", tc.in, err, tc.wantErr)
			}
		})
	}
}

func TestNewlineTerminated(t *testing.T) {
	if got := string(newlineTerminated([]byte("a"))); got != "a\n" {
		t.Errorf("newlineTerminated(%q) = %q", "a", got)
	}
	if got := string(newlineTerminated([]byte("a\n"))); got != "a\n" {
		t.Errorf("newlineTerminated(%q) = %q", "a\n", got)
	}
	if got := string(newlineTerminated(nil)); got != "" {
		t.Errorf("newlineTerminated(nil) = %q", got)
	}
}

// TestPromptSaysWhatTheCatalogIs is a test of the prompt itself, which is the
// whole feature: an edit that drops the schema or the output contract would not
// fail to compile, it would quietly start producing catalogs that do not load.
func TestPromptSaysWhatTheCatalogIs(t *testing.T) {
	for _, want := range []string{
		"version: 2", "processes:", "readiness_probe", "ready_log_line",
		"shutdown", "lease", "depends_on", "restart", "group", "replicas",
		"bin ", "port ",
		"mesh.http-addr", "ox-<name>-apiserver",
		"code fences", // the output contract
		"~/.onex",     // where the config of a service actually lives
	} {
		if !strings.Contains(catalogPrompt, want) {
			t.Errorf("the prompt no longer mentions %q", want)
		}
	}
}

func TestToolAvailableMatchesWhatIsGranted(t *testing.T) {
	for _, tool := range initAgentTools {
		if !toolAvailable(tool) {
			t.Errorf("%s is granted but reported as unavailable", tool)
		}
	}
	for _, tool := range []string{"Bash", "Write", "Edit", "Task", "WebFetch"} {
		if toolAvailable(tool) {
			t.Errorf("%s is available, and this command must not grant it", tool)
		}
	}
}
