package templatecheck

import (
	"os"
	"path/filepath"
	"testing"

	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/cmd/create"
	"code.feizaonet.com/ai/harness/internal/harness/file"
)

// TestGarbleRendersProjectTemplates runs the real generator with every
// component type present (web, job, mq, mcp, cli).
//
// Run it under `garble test` (make test.garble). garble renames struct field
// names unless they are anchored for reflection; text/template resolves
// {{.Web}}/{{.CLI}} by name at runtime, so without the anchor in package types
// this fails with "can't evaluate field Web".
func TestGarbleRendersProjectTemplates(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "onexstack.yaml")
	config := []byte(`scaffold: harness
metadata:
  modulePath: example.com/garble-smoke
  makefileMode: unstructured
  image:
    dockerfileMode: combined
    distrolessMode: auto
webServers:
  - binaryName: smoke-apiserver
    webFramework: gin
    storageType: memory
    appFramework: onex
jobServers:
  - binaryName: smoke-jobserver
    storageType: memory
    appFramework: onex
mqServers:
  - binaryName: smoke-mqserver
    mqFramework: kafka
    storageType: memory
    appFramework: onex
mcpServers:
  - binaryName: smoke-mcpserver
    storageType: memory
    appFramework: onex
cliTools:
  - binaryName: smoke-cli
`)
	if err := os.WriteFile(configPath, config, 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	opts := create.NewProjectOptions(genericiooptions.IOStreams{})
	opts.Config = configPath
	opts.Force = true
	if err := opts.Complete(nil, nil, []string{dir}); err != nil {
		t.Fatalf("Complete(): %v", err)
	}
	if err := opts.Validate(nil, nil); err != nil {
		t.Fatalf("Validate(): %v", err)
	}

	fm := file.NewFileManager(opts.RootDir, true)
	if err := opts.Generate(nil, fm); err != nil {
		t.Fatalf("Generate(): %v", err)
	}

	for _, relPath := range []string{
		"PROJECT",
		"Makefile",
		"go.mod",
		filepath.Join("cmd", "smoke-apiserver", "main.go"),
		filepath.Join("cmd", "smoke-jobserver", "main.go"),
		filepath.Join("cmd", "smoke-mqserver", "main.go"),
		filepath.Join("cmd", "smoke-mcpserver", "main.go"),
		filepath.Join("cmd", "smoke-cli", "main.go"),
	} {
		if _, err := os.Stat(filepath.Join(dir, relPath)); err != nil {
			t.Errorf("missing generated file %s: %v", relPath, err)
		}
	}
}
