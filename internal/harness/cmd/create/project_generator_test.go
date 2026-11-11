package create

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/types"
)

// existingProjectYAML mimics a PROJECT written by another harness version: it
// carries the onexmeshProtocol field, which this version only keeps as an opaque
// value.
const existingProjectYAML = `scaffold: harness
version: v0.14.3
metadata:
  modulePath: github.com/feizaonet/onex
  shortDescription: OneX platform backend service.
  longMessage: OneX platform backend service.
  image:
    registryPrefix: ccr.ccs.tencentyun.com/feizaonet
    dockerfileMode: combined
    distrolessMode: auto
  deploymentMethod: docker
  makefileMode: unstructured
  author: Colin Kong
  email: colin404@foxmail.com
webServers:
  - binaryName: ox-iam-apiserver
    webFramework: gin
    storageType: memory
    withOTel: true
    serviceRegistry: polaris
    appFramework: onex
    sdkType: rest
    onexmeshProtocol: http
`

func TestLoadProjectForMerge(t *testing.T) {
	t.Run("missing project", func(t *testing.T) {
		proj, err := LoadProjectForMerge(filepath.Join(t.TempDir(), known.ProjectFileName))
		if err != nil {
			t.Fatalf("LoadProjectForMerge() error = %v, want nil", err)
		}
		if proj != nil {
			t.Errorf("LoadProjectForMerge() = %+v, want nil project", proj)
		}
	})

	t.Run("strict decodable project", func(t *testing.T) {
		path := writeProjectFile(t, existingProjectYAML)

		var (
			proj *types.Project
			err  error
		)
		out := captureStdout(t, func() { proj, err = LoadProjectForMerge(path) })
		if err != nil {
			t.Fatalf("LoadProjectForMerge() error = %v, want nil", err)
		}
		if strings.Contains(out, "WARNING") {
			t.Errorf("LoadProjectForMerge() warned about a decodable project: %s", out)
		}
		if proj.Metadata.ModulePath != "github.com/feizaonet/onex" {
			t.Errorf("LoadProjectForMerge() modulePath = %q, want github.com/feizaonet/onex", proj.Metadata.ModulePath)
		}
		if len(proj.WebServers) != 1 {
			t.Fatalf("LoadProjectForMerge() got %d web servers, want 1", len(proj.WebServers))
		}
		if got := proj.WebServers[0].OnexmeshProtocol; got != "http" {
			t.Errorf("LoadProjectForMerge() onexmeshProtocol = %q, want http", got)
		}
	})

	t.Run("unknown field falls back to lenient decoding", func(t *testing.T) {
		path := writeProjectFile(t, existingProjectYAML+"legacyFoo: bar\n")

		var (
			proj *types.Project
			err  error
		)
		out := captureStdout(t, func() { proj, err = LoadProjectForMerge(path) })
		if err != nil {
			t.Fatalf("LoadProjectForMerge() error = %v, want nil", err)
		}
		if !strings.Contains(out, "WARNING") || !strings.Contains(out, "unknown or invalid fields") {
			t.Errorf("LoadProjectForMerge() output = %s, want an unknown-fields warning", out)
		}
		if !strings.Contains(out, "legacyFoo") {
			t.Errorf("LoadProjectForMerge() output = %s, want it to name the unknown field", out)
		}
		if proj.Metadata.ModulePath != "github.com/feizaonet/onex" {
			t.Errorf("LoadProjectForMerge() modulePath = %q, want the existing value", proj.Metadata.ModulePath)
		}
		if len(proj.WebServers) != 1 {
			t.Errorf("LoadProjectForMerge() got %d web servers, want 1", len(proj.WebServers))
		}
	})

	t.Run("corrupt project", func(t *testing.T) {
		path := writeProjectFile(t, "scaffold: harness\nmetadata:\n  modulePath: [\n")

		_, err := LoadProjectForMerge(path)
		if err == nil {
			t.Fatal("LoadProjectForMerge() = nil, want error")
		}
		if !strings.Contains(err.Error(), "strict decode failed") {
			t.Errorf("LoadProjectForMerge() error = %v, want it to report the strict decode failure", err)
		}
	})
}

func TestValidateProjectBinaryNames(t *testing.T) {
	tests := []struct {
		name    string
		proj    *types.Project
		wantErr string
	}{
		{name: "nil project"},
		{
			name: "valid names",
			proj: &types.Project{
				WebServers: []*types.WebServer{{BinaryName: "ox-iam-apiserver"}},
				JobServers: []*types.JobServer{{BinaryName: "mb-jobserver"}},
			},
		},
		{
			name:    "nil service entries",
			proj:    &types.Project{JobServers: []*types.JobServer{nil}},
			wantErr: "",
		},
		{
			name:    "invalid jobserver name",
			proj:    &types.Project{JobServers: []*types.JobServer{{BinaryName: "ox-job--storage-type=postgresql"}}},
			wantErr: "jobserver",
		},
		{
			name:    "invalid webserver name",
			proj:    &types.Project{WebServers: []*types.WebServer{{BinaryName: "mb-apiserver--storage-type=mysql"}}},
			wantErr: "webserver",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateProjectBinaryNames(tc.proj)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("validateProjectBinaryNames() = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("validateProjectBinaryNames() = nil, want error")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("validateProjectBinaryNames() error = %v, want it to name the %q service", err, tc.wantErr)
			}
		})
	}
}

// TestGenerateProjectRejectsInvalidBinaryName asserts that an invalid
// --binary-name is rejected before anything is written to disk.
func TestGenerateProjectRejectsInvalidBinaryName(t *testing.T) {
	workDir := t.TempDir()
	fm := file.NewFileManager(workDir, false)
	proj := newJobServerProject(t, workDir, "ox-jobserver--storage-type=postgresql")

	err := generateProject(proj, fm, false)
	if err == nil {
		t.Fatal("generateProject() = nil, want error")
	}
	if !strings.Contains(err.Error(), "--storage-type") {
		t.Errorf("generateProject() error = %v, want it to name the glued flag", err)
	}

	entries, readErr := os.ReadDir(workDir)
	if readErr != nil {
		t.Fatalf("read work dir: %v", readErr)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Errorf("generateProject() wrote %v before failing, want nothing", names)
	}
}

// TestGenerateProjectMergesExistingProject asserts that extending a project
// keeps the services and metadata already recorded in its PROJECT file.
func TestGenerateProjectMergesExistingProject(t *testing.T) {
	workDir := t.TempDir()
	writeProjectFileTo(t, filepath.Join(workDir, known.ProjectFileName), existingProjectYAML)

	fm := file.NewFileManager(workDir, false)
	proj := newJobServerProject(t, workDir, "mb-jobserver")

	var err error
	out := captureStdout(t, func() { err = generateProject(proj, fm, false) })
	if err != nil {
		t.Fatalf("generateProject() error = %v", err)
	}
	if strings.Contains(out, "WARNING") {
		t.Errorf("generateProject() warned about a PROJECT it can decode: %s", out)
	}

	saved, readErr := os.ReadFile(filepath.Join(workDir, known.ProjectFileName))
	if readErr != nil {
		t.Fatalf("read PROJECT: %v", readErr)
	}
	for _, want := range []string{
		"modulePath: github.com/feizaonet/onex",
		"registryPrefix: ccr.ccs.tencentyun.com/feizaonet",
		"binaryName: ox-iam-apiserver",
		"onexmeshProtocol: http",
		"binaryName: mb-jobserver",
	} {
		if !strings.Contains(string(saved), want) {
			t.Errorf("merged PROJECT is missing %q:\n%s", want, saved)
		}
	}
}

// TestGenerateProjectRendersWebServerTemplates asserts that the project-level
// templates render correctly for a project that contains a web server:
//   - the Makefile default target includes the code-generation prerequisites;
//   - golang.mk discovers the binaries under cmd/;
//   - the generated config nests the HTTP listener under "insecure", matching
//     the ServerOptions mapstructure tags.
func TestGenerateProjectRendersWebServerTemplates(t *testing.T) {
	workDir := t.TempDir()
	fm := file.NewFileManager(workDir, false)

	proj := &types.Project{
		Scaffold: "harness",
		Metadata: &types.Metadata{MakefileMode: known.MakefileModeStructured},
		WebServers: []*types.WebServer{{
			BinaryName:   "test-apiserver",
			WebFramework: known.WebFrameworkGin,
			StorageType:  known.StorageTypeMemory,
			AppFramework: known.AppFrameworkOneX,
			WithOTel:     true,
		}},
	}
	proj = buildCompleteProject(correctProjectConfig(proj), workDir)

	var err error
	discardStdout(t, func() { err = generateProject(proj, fm, false) })
	if err != nil {
		t.Fatalf("generateProject() error = %v", err)
	}

	readWant := func(relPath, want string) {
		t.Helper()
		content, readErr := os.ReadFile(filepath.Join(workDir, relPath))
		if readErr != nil {
			t.Fatalf("read %s: %v", relPath, readErr)
		}
		if !strings.Contains(string(content), want) {
			t.Errorf("%s is missing %q:\n%s", relPath, want, content)
		}
	}

	readWant("Makefile", "all: deps protoc tidy format generate build")
	readWant("scripts/make-rules/golang.mk", "CMD_DIRS := $(wildcard $(PROJ_ROOT_DIR)/cmd/*)")
	readWant(filepath.Join("configs", "test-apiserver.yaml"), "insecure:\n  addr: 0.0.0.0:5555")
}

// newJobServerProject builds the same project the create jobserver command
// builds for the given binary name.
func newJobServerProject(t *testing.T, workDir, binaryName string) *types.Project {
	t.Helper()

	proj := &types.Project{
		Scaffold: "harness",
		Metadata: &types.Metadata{},
		JobServers: []*types.JobServer{{
			BinaryName:   binaryName,
			StorageType:  known.StorageTypeMemory,
			AppFramework: known.AppFrameworkOneX,
		}},
	}
	return buildCompleteProject(correctProjectConfig(proj), workDir)
}

// writeProjectFile writes the given PROJECT content into a fresh temp dir.
func writeProjectFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), known.ProjectFileName)
	writeProjectFileTo(t, path, content)
	return path
}

// writeProjectFileTo writes the given PROJECT content to path.
func writeProjectFileTo(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// discardStdout runs fn with os.Stdout redirected to /dev/null. Unlike
// captureStdout it is safe when fn writes more than a pipe buffer.
func discardStdout(t *testing.T, fn func()) {
	t.Helper()

	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer func() { _ = devNull.Close() }()

	origStdout := os.Stdout
	os.Stdout = devNull
	defer func() { os.Stdout = origStdout }()

	fn()
}

// captureStdout runs fn with os.Stdout redirected and returns what it printed.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("create pipe: %v", err)
	}

	origStdout := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = origStdout }()

	// Drain the pipe concurrently: commands that print more than the OS pipe
	// buffer would otherwise block forever before fn returns.
	outCh := make(chan string, 1)
	go func() {
		out, _ := io.ReadAll(reader)
		outCh <- string(out)
	}()

	fn()

	if err := writer.Close(); err != nil {
		t.Fatalf("close pipe writer: %v", err)
	}
	out := <-outCh
	if err := reader.Close(); err != nil {
		t.Fatalf("close pipe reader: %v", err)
	}

	return out
}
