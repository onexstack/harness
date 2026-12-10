package create

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQuickstartCompleteResolvesProjectPaths(t *testing.T) {
	t.Run("absolute path", func(t *testing.T) {
		abs := filepath.Join(t.TempDir(), "abs-proj")
		o := &QuickstartOptions{}
		if err := o.Complete(nil, nil, []string{abs}); err != nil {
			t.Fatalf("Complete(): %v", err)
		}
		if o.ProjectRootDir != abs {
			t.Errorf("ProjectRootDir = %q, want %q", o.ProjectRootDir, abs)
		}
		if o.ProjectName != "abs-proj" {
			t.Errorf("ProjectName = %q, want %q", o.ProjectName, "abs-proj")
		}
		if want := "github.com/onexstack/abs-proj"; o.ModuleName != want {
			t.Errorf("ModuleName = %q, want %q", o.ModuleName, want)
		}
	})

	t.Run("relative path", func(t *testing.T) {
		wd, err := os.Getwd()
		if err != nil {
			t.Fatalf("Getwd(): %v", err)
		}
		o := &QuickstartOptions{}
		if err := o.Complete(nil, nil, []string{"./rel-proj"}); err != nil {
			t.Fatalf("Complete(): %v", err)
		}
		if want := filepath.Join(wd, "rel-proj"); o.ProjectRootDir != want {
			t.Errorf("ProjectRootDir = %q, want %q", o.ProjectRootDir, want)
		}
		if o.ProjectName != "rel-proj" {
			t.Errorf("ProjectName = %q, want %q", o.ProjectName, "rel-proj")
		}
	})
}
