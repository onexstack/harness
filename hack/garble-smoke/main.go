// Command garble-smoke renders a multi-component project through the real
// generator and fails if any text/template lookup breaks.
//
// It exists because the failure it guards against only appears in binaries
// built with garble: garble renames struct field names unless they are anchored
// for reflection, while text/template resolves {{.Web}}/{{.CLI}} by name at
// runtime. A normal `go test` cannot reproduce that. `garble test` is also not
// usable here: its test binary pulls k8s.io/utils/dump -> go-spew, whose
// reflection bypass panics on Go 1.27. A plain garble-built main imports only
// the production dependency graph, which is exactly what release ships.
//
// Run through `make test.garble`; do not ship this binary.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/cmd/create"
	"code.feizaonet.com/ai/harness/internal/harness/file"
)

const config = `scaffold: harness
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
`

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "garble-smoke: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("garble-smoke: project templates rendered")
}

func run() error {
	dir, err := os.MkdirTemp("", "harness-garble-smoke-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	configPath := filepath.Join(dir, "onexstack.yaml")
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		return err
	}

	outDir := filepath.Join(dir, "project")
	opts := create.NewProjectOptions(genericiooptions.IOStreams{})
	opts.Config = configPath
	opts.Force = true
	if err := opts.Complete(nil, nil, []string{outDir}); err != nil {
		return err
	}
	if err := opts.Validate(nil, nil); err != nil {
		return err
	}

	fm := file.NewFileManager(opts.RootDir, true)
	if err := opts.Generate(nil, fm); err != nil {
		return err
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
		if _, err := os.Stat(filepath.Join(outDir, relPath)); err != nil {
			return fmt.Errorf("missing generated file %s: %w", relPath, err)
		}
	}
	return nil
}
