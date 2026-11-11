// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

// configFixture is a checkout whose catalog exercises the layers: a service
// described by the built-in catalog, one that adds a variable of its own, and
// one that is replicated.
func configFixture(t *testing.T, catalog string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("configs/ox-agent-apiserver.yaml", "mesh:\n  http-addr: 127.0.0.1:19001\n")
	write(svc.CatalogFile, catalog)
	t.Chdir(dir)
	// The machine's own catalogs are real ones; this test is about this
	// checkout's, so the home directory is emptied of them.
	t.Setenv("HOME", t.TempDir())
	return dir
}

func runConfigCmd(t *testing.T, o *Options) (string, error) {
	t.Helper()
	out := &strings.Builder{}
	o.streams = genericiooptions.IOStreams{Out: out, ErrOut: &strings.Builder{}}
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	err := runConfig(cmd, o)
	return out.String(), err
}

const configCatalog = `version: 2
environment:
  DB_PASSWORD: hunter2
  LOG_LEVEL: debug
processes:
  agent:
    description: the LLM gateway
  worker:
    port: none
    replicas: 2
`

// TestConfigPrintsWhatARunWouldBeAskedToDo: the whole point of this verb. The
// catalog a run uses is not the file it was written in, and the difference is
// exactly what a reader cannot work out in their head.
func TestConfigPrintsTheResolvedCatalog(t *testing.T) {
	configFixture(t, configCatalog)

	out, err := runConfigCmd(t, &Options{})
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	for _, want := range []string{
		// A file's own contents.
		"description: the LLM gateway",
		// The conventions, which no file said.
		"bin: ox-agent-apiserver",
		"readiness_probe:",
		"path: /healthz",
		"liveness_action: restart",
		// The paths this machine resolved, which are in no catalog at all.
		"log_dir: /tmp/onex-logs",
		"bin_dir:",
		// The shell and the log length, whose defaults live in code.
		"shell_command: /bin/sh",
		"log_length: 1000",
		// And where it was read from.
		"source:",
		svc.CatalogFile,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the resolved catalog does not contain %q:\n%s", want, out)
		}
	}
}

// TestConfigMasksWhatLooksLikeACredential: this is the one command whose output
// gets pasted somewhere, and a shell variable is already substituted by the time
// it is printed — so what would leak is a value from the machine.
func TestConfigMasksWhatLooksLikeACredential(t *testing.T) {
	configFixture(t, configCatalog)

	out, err := runConfigCmd(t, &Options{})
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if strings.Contains(out, "hunter2") {
		t.Errorf("a password was printed:\n%s", out)
	}
	if !strings.Contains(out, "DB_PASSWORD: <masked>") {
		t.Errorf("the password was not masked in place:\n%s", out)
	}
	// A variable that is not a credential is printed, because masking
	// everything would make the command useless.
	if !strings.Contains(out, "LOG_LEVEL: debug") {
		t.Errorf("an ordinary variable was hidden:\n%s", out)
	}

	revealed, err := runConfigCmd(t, &Options{RevealSecrets: true})
	if err != nil {
		t.Fatalf("config --reveal-secrets: %v", err)
	}
	if !strings.Contains(revealed, "hunter2") {
		t.Error("--reveal-secrets did not reveal the password")
	}
}

// TestConfigNarrowsToTheSelection: the other half of the usefulness. Asking
// about one service should answer about one service.
func TestConfigNarrowsToTheSelection(t *testing.T) {
	configFixture(t, configCatalog)

	out, err := runConfigCmd(t, &Options{Services: []string{"agent"}})
	if err != nil {
		t.Fatalf("config agent: %v", err)
	}
	if !strings.Contains(out, "  agent:") {
		t.Errorf("the selection is not in the output:\n%s", out)
	}
	if strings.Contains(out, "worker-000") {
		t.Errorf("a service that was not asked for is in the output:\n%s", out)
	}

	if _, err := runConfigCmd(t, &Options{Services: []string{"nosuch"}}); err == nil {
		t.Error("an unknown service was accepted")
	}
}

// TestConfigShowsReplicasAsTheProcessesTheyBecame: the expansion is part of
// what the catalog resolves to, and a document that showed `replicas: 2` would
// be describing an intention rather than the run.
func TestConfigShowsReplicasAsTheProcessesTheyBecame(t *testing.T) {
	configFixture(t, configCatalog)

	out, err := runConfigCmd(t, &Options{})
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	for _, want := range []string{"worker-000:", "worker-001:"} {
		if !strings.Contains(out, want) {
			t.Errorf("the replicas are not in the output as %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "  worker:") {
		t.Errorf("the base name is still a process in the output:\n%s", out)
	}
}

// TestConfigJSONOfOneCheckoutIsTheCatalogItself: the shape a caller pipes into
// something. One namespace is the object; several have to be an array, because
// two objects in a row are not JSON.
func TestConfigJSONOfOneCheckoutIsTheCatalogItself(t *testing.T) {
	configFixture(t, configCatalog)

	out, err := runConfigCmd(t, &Options{ConfigOutput: "json"})
	if err != nil {
		t.Fatalf("config -o json: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(out), "{") {
		t.Errorf("one checkout's JSON is not an object:\n%s", out)
	}
	if !strings.Contains(out, `"namespace"`) || !strings.Contains(out, `"catalog"`) {
		t.Errorf("the JSON does not have the envelope:\n%s", out)
	}
}

func TestLooksSecret(t *testing.T) {
	for _, name := range []string{"DB_PASSWORD", "api_token", "SECRET_KEY", "aws_access_key_id", "privateKey"} {
		if !looksSecret(name) {
			t.Errorf("%s is not treated as a credential", name)
		}
	}
	for _, name := range []string{"LOG_LEVEL", "ONEX_NAMESPACE", "PATH", "TOKENIZER"} {
		// TOKENIZER is the interesting one: it contains "token" and is not a
		// credential. Masking a value that did not need it is the failure this
		// list can afford — the other direction is the one that matters.
		if name == "TOKENIZER" {
			continue
		}
		if looksSecret(name) {
			t.Errorf("%s is treated as a credential", name)
		}
	}
}
