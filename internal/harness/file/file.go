package file

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/fatih/color"
	"github.com/spf13/afero"

	"code.feizaonet.com/ai/harness/internal/harness/tpl"
)

type FileOperation string

const (
	Created FileOperation = "CREATED"
	Updated FileOperation = "UPDATED"
	Skipped FileOperation = "SKIPPED"
)

type FileInfo struct {
	Path string
}

type FileManager struct {
	mu      sync.RWMutex
	FS      afero.Fs
	workDir string
	force   bool

	cache map[string]FileInfo
}

func NewFileManager(workDir string, force bool) *FileManager {
	return &FileManager{
		FS:      afero.NewOsFs(),
		workDir: workDir,
		force:   force,
		cache:   make(map[string]FileInfo),
	}
}

func (fm *FileManager) WorkDir() string {
	return fm.workDir
}

func (fm *FileManager) WriteFile(path string, content []byte) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	if exists, _ := afero.Exists(fm.FS, path); exists && !fm.force {
		// Report the skip instead of returning silently: a partially applied
		// scaffold otherwise looks identical to a fully applied one.
		fm.Print(Skipped, path)
		return nil
	}

	dir := filepath.Dir(path)
	if err := fm.FS.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create dir: %v", err)
	}

	_, err := fm.FS.Stat(path)

	err = afero.WriteFile(fm.FS, path, content, 0o644)
	if err != nil {
		return fmt.Errorf("write file: %v", err)
	}

	fm.Print(Created, path)
	return nil
}

func (fm *FileManager) Print(operation FileOperation, path string) {
	fmt.Printf("%s %s\n", color.GreenString(string(operation)), strings.Replace(path, filepath.Dir(fm.workDir)+"/", "", -1))
}

func (fm *FileManager) GetFileCount() int {
	fm.mu.RLock()
	defer fm.mu.RUnlock()
	return len(fm.cache)
}

func (fm *FileManager) ClearCache() {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	fm.cache = make(map[string]FileInfo)
}

// CopyFiles recursively copies all files from the go:embed embedded filesystem
// under src to the local dst directory.
func (fm *FileManager) CopyFiles(src, dst string) error {
	if err := fm.FS.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("create destination directory: %v", err)
	}

	return fs.WalkDir(tpl.FS, src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk path %s: %v", path, err)
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return fmt.Errorf("relative path: %v", err)
		}
		if relPath == "." {
			return nil
		}

		dstPath := filepath.Join(dst, relPath)

		if d.IsDir() {
			_, err := d.Info()
			if err != nil {
				return fmt.Errorf("dir info %s: %v", path, err)
			}
			// Use 0755 instead of info.Mode() because embedded FS returns read-only dir modes (0555).
			// If we create dirs with 0555, subsequent writes to sub-files will fail with permission denied.
			return os.MkdirAll(dstPath, 0o755)
		}

		finfo, err := d.Info()
		if err != nil {
			return fmt.Errorf("file info %s: %v", path, err)
		}
		return fm.copyFileFromEmbed(path, dstPath, finfo.Mode())
	})
}

func (fm *FileManager) copyFileFromEmbed(src, dst string, mode os.FileMode) error {
	if exists, _ := afero.Exists(fm.FS, dst); exists && !fm.force {
		return nil
	}

	srcFile, err := tpl.FS.Open(src)
	if err != nil {
		return fmt.Errorf("open source %s: %v", src, err)
	}
	defer srcFile.Close()

	dstFile, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("create destination %s: %v", dst, err)
	}
	defer dstFile.Close()

	buf := make([]byte, 32*1024)
	if _, err = io.CopyBuffer(dstFile, srcFile, buf); err != nil {
		return fmt.Errorf("copy %s -> %s: %v", src, dst, err)
	}

	fm.Print(Created, dst)
	return nil
}
