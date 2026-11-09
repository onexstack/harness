package create

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/onexai/file"
	"code.feizaonet.com/ai/harness/internal/onexai/known"
	"code.feizaonet.com/ai/harness/internal/onexai/types"
)

// existingProjectYAML mimics a PROJECT written by another harness version: it
// carries the onexmeshProtocol field, which this version only keeps as an opaque
// value.
const existingProjectYAML = `scaffold: onexai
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
		path := writeProjectFile(t, "scaffold: onexai\nmetadata:\n  modulePath: [\n")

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

// newJobServerProject builds the same project the create jobserver command
// builds for the given binary name.
func newJobServerProject(t *testing.T, workDir, binaryName string) *types.Project {
	t.Helper()

	proj := &types.Project{
		Scaffold: "onexai",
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

	fn()

	if err := writer.Close(); err != nil {
		t.Fatalf("close pipe writer: %v", err)
	}
	out, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read pipe: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("close pipe reader: %v", err)
	}

	return string(out)
}
