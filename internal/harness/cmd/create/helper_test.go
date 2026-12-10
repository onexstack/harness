package create

import (
	"os"
	"path/filepath"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/validation"
)

func TestMustModulePathFallback(t *testing.T) {
	tests := []struct {
		name string
		dir  string
		want string
	}{
		{name: "plain directory", dir: "my-cli", want: "github.com/onexstack/my-cli"},
		{name: "underscore and dot", dir: "My_App.v2", want: "github.com/onexstack/my-app-v2"},
		{name: "spaces collapse", dir: "my  app", want: "github.com/onexstack/my-app"},
		{name: "empty after sanitize", dir: "___", want: "github.com/onexstack/app"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), tc.dir)
			if err := os.MkdirAll(root, 0o755); err != nil {
				t.Fatalf("MkdirAll: %v", err)
			}

			got := MustModulePath("", root)
			if got != tc.want {
				t.Fatalf("MustModulePath(\"\", %q) = %q, want %q", tc.dir, got, tc.want)
			}
			if err := validation.ValidateModulePath(got); err != nil {
				t.Fatalf("fallback module path %q is invalid: %v", got, err)
			}
		})
	}
}

func TestMustModulePathExplicitWins(t *testing.T) {
	root := filepath.Join(t.TempDir(), "my-cli")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if got, want := MustModulePath("example.com/acme/my-cli", root), "example.com/acme/my-cli"; got != want {
		t.Fatalf("MustModulePath() = %q, want %q", got, want)
	}
}

func TestMustModulePathReadsGoMod(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/acme/svc\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if got, want := MustModulePath("", root), "example.com/acme/svc"; got != want {
		t.Fatalf("MustModulePath() = %q, want %q", got, want)
	}
}
