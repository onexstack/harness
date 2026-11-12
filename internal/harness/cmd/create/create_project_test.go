package create

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/known"
)

func TestResolveDefaultProjectConfig(t *testing.T) {
	yamlName := defaultProjectConfigName
	projectName := known.ProjectFileName

	tests := []struct {
		name    string
		prepare func(t *testing.T, dir string)
		want    string
		wantErr string
	}{
		{
			name: "only PROJECT",
			prepare: func(t *testing.T, dir string) {
				writeResolveTestFile(t, filepath.Join(dir, projectName))
			},
			want: projectName,
		},
		{
			name: "only onexstack.yaml",
			prepare: func(t *testing.T, dir string) {
				writeResolveTestFile(t, filepath.Join(dir, yamlName))
			},
			want: yamlName,
		},
		{
			name: "both, onexstack.yaml wins",
			prepare: func(t *testing.T, dir string) {
				writeResolveTestFile(t, filepath.Join(dir, projectName))
				writeResolveTestFile(t, filepath.Join(dir, yamlName))
			},
			want: yamlName,
		},
		{
			name:    "neither",
			prepare: func(t *testing.T, dir string) {},
			wantErr: yamlName,
		},
		{
			name: "onexstack.yaml is a directory, PROJECT is a file",
			prepare: func(t *testing.T, dir string) {
				if err := os.Mkdir(filepath.Join(dir, yamlName), 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
				writeResolveTestFile(t, filepath.Join(dir, projectName))
			},
			want: projectName,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tc.prepare(t, dir)

			got, err := resolveDefaultProjectConfig(dir)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("resolveDefaultProjectConfig() = %q, want error", got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("error = %v, want it to mention %q", err, tc.wantErr)
				}
				if !strings.Contains(err.Error(), projectName) {
					t.Errorf("error = %v, want it to mention the %q fallback", err, projectName)
				}
				return
			}

			if err != nil {
				t.Fatalf("resolveDefaultProjectConfig() error = %v", err)
			}
			if want := filepath.Join(dir, tc.want); got != want {
				t.Errorf("resolveDefaultProjectConfig() = %q, want %q", got, want)
			}
		})
	}
}

// TestProjectOptionsCompleteBase64WithoutFiles locks the quickstart path: a
// base64 config must not require onexstack.yaml or PROJECT to exist.
func TestProjectOptionsCompleteBase64WithoutFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "not-created")
	config := []byte("scaffold: harness\nmetadata:\n  modulePath: example.com/base64\n")
	opts := NewProjectOptions(genericiooptions.IOStreams{})
	opts.ConfigBase64 = base64.StdEncoding.EncodeToString(config)

	if err := opts.Complete(nil, nil, []string{dir}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if opts.Config != "" {
		t.Errorf("Complete() set Config = %q, want empty for a base64 config", opts.Config)
	}
	if opts.Project == nil || opts.Project.M == nil {
		t.Fatalf("Complete() did not build the project")
	}
	if opts.Project.M.ModuleName != "example.com/base64" {
		t.Errorf("ModuleName = %q, want example.com/base64", opts.Project.M.ModuleName)
	}
}

func writeResolveTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("scaffold: harness\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
