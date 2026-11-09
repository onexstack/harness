// Package tpl holds all template files (project scaffolds, conventions,
// knowledgebase, and helper templates) embedded into the onexai binary
// using statik. Unlike go:embed, statik follows symlinks natively, so
// template boilerplate shared via symlinks (e.g., project/cmd/mb-mcpserver/
// symlinks to project/cmd/mb-apiserver/) works without any extra wrapper.
//
// The embedded paths mirror the on-disk structure under internal/onexai/tpl/.
// For example, the file "project/configs/mb-apiserver.yaml" on disk is accessed
// as "/project/configs/mb-apiserver.yaml" in the embedded filesystem.
//
// All callers MUST use paths with a leading "/" (e.g., "/project/go.mod").
// The adapter passes paths through to statik's http.FileSystem directly
// without adding or stripping any "/" prefix.
//
// Regenerate the embedded data after changing template files:
//
//	go generate ./internal/onexai/tplgen/...
package tpl

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"

	"github.com/fatih/color"
	statikfs "github.com/rakyll/statik/fs"

	// Trigger init() registration of statik ZIP data before FS is
	// initialized below. Statik's init runs first because tpl imports
	// this package, guaranteeing the data is registered.
	_ "code.feizaonet.com/ai/harness/internal/onexai/tplgen"
)

// FS is the public embedded filesystem. statik follows symlinks natively, so
// the old symlinkFS wrapper and symlinks_gen.go are no longer needed.
var FS fs.FS = mustNewStatikFS()

func mustNewStatikFS() fs.FS {
	hfs, err := statikfs.New()
	if err != nil {
		panic(fmt.Sprintf("statik: failed to initialize filesystem: %v", err))
	}
	return &statikAdapter{hfs: hfs}
}

// statikAdapter wraps statik's http.FileSystem to implement io/fs.FS and its
// optional interfaces (ReadFileFS, ReadDirFS, StatFS). This is needed because
// consumers in file/file.go use tpl.FS directly with fs.WalkDir and fs.ReadFile.
//
// http.File already satisfies fs.File (Read, Close, Stat), so Open requires no
// conversion. The adapter is ~50 lines vs the ~175-line symlinkFS it replaces.
type statikAdapter struct {
	hfs http.FileSystem
}

// Open implements fs.FS.
func (a *statikAdapter) Open(name string) (fs.File, error) {
	return a.hfs.Open(name)
}

// ReadFile implements fs.ReadFileFS. It reads the entire file identified by name
// and returns its content. fs.ReadFile uses this method when the FS implements
// ReadFileFS, avoiding a separate Open+ReadAll sequence.
func (a *statikAdapter) ReadFile(name string) ([]byte, error) {
	f, err := a.hfs.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// ReadDir implements fs.ReadDirFS. It reads the directory named by dirname and
// returns a list of directory entries. fs.WalkDir uses this to walk the FS tree.
// statik's http.File has Readdir which returns []os.FileInfo; os.FileInfo has
// been an alias for fs.FileInfo since Go 1.17, so fs.FileInfoToDirEntry works.
func (a *statikAdapter) ReadDir(name string) ([]fs.DirEntry, error) {
	f, err := a.hfs.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// http.File has Readdir, but the concrete type from statik also
	// implements the same interface. Use a type assertion for safety.
	type readDirFile interface {
		Readdir(count int) ([]fs.FileInfo, error)
	}
	df, ok := f.(readDirFile)
	if !ok {
		return nil, fmt.Errorf("statik: cannot read directory %q", name)
	}

	infos, err := df.Readdir(-1)
	if err != nil {
		return nil, err
	}

	entries := make([]fs.DirEntry, len(infos))
	for i, info := range infos {
		entries[i] = fs.FileInfoToDirEntry(info)
	}
	return entries, nil
}

// Stat implements fs.StatFS. Returns an fs.FileInfo describing the named file.
// fs.Stat uses this method when the FS implements StatFS.
func (a *statikAdapter) Stat(name string) (fs.FileInfo, error) {
	f, err := a.hfs.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

// --- Public accessor functions -------------------------------------------------
//
// All of the following functions preserve the pre-existing API surface. They
// delegate to the adapter via the FS variable or standard library helpers.
// Callers MUST pass paths with a leading "/" (e.g., "/project/go.mod").

// ReadFileString reads path from the embedded filesystem and returns its
// content as a string along with any error encountered.
func ReadFileString(path string) (string, error) {
	f, err := FS.Open(path)
	if err != nil {
		return "", fmt.Errorf("open %q: %w", path, err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return "", fmt.Errorf("read %q: %w", path, err)
	}
	return string(data), nil
}

// ReadFileStringOrEmpty is the legacy ReadFileString behavior:
// on error it prints to stderr and returns an empty string.
// Deprecated: use ReadFileString and handle the error explicitly.
func ReadFileStringOrEmpty(path string) string {
	red := color.New(color.FgRed)
	s, err := ReadFileString(path)
	if err != nil {
		red.Printf("Failed to read file %q, Error: %v\n", path, err)
		return ""
	}
	return s
}

// ReadFile reads path from the embedded filesystem and returns the raw bytes.
func ReadFile(path string) ([]byte, error) {
	return fs.ReadFile(FS, path)
}

// Open opens path from the embedded filesystem. It returns an fs.File
// compatible with fs.WalkDir.
func Open(path string) (fs.File, error) {
	return FS.Open(path)
}

// Stat returns an fs.FileInfo for the given path.
func Stat(path string) (fs.FileInfo, error) {
	return fs.Stat(FS, path)
}

// Sub returns an fs.FS rooted at dir for use with fs.WalkDir.
func Sub(dir string) (fs.FS, error) {
	return fs.Sub(FS, dir)
}

// WalkDir is a convenience wrapper around fs.WalkDir.
func WalkDir(root string, fn fs.WalkDirFunc) error {
	return fs.WalkDir(FS, root, fn)
}

// ReadDir reads the directory named by path and returns a list of directory
// entries.
func ReadDir(path string) ([]fs.DirEntry, error) {
	return fs.ReadDir(FS, path)
}

// ContentDir returns a string representation of the directory structure at path
// for debugging purposes.
func ContentDir(path string) (string, error) {
	entries, err := ReadDir(path)
	if err != nil {
		return "", fmt.Errorf("read dir %q: %w", path, err)
	}
	return fmt.Sprintf("%v", entries), nil
}
