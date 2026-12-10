// Package tpl holds all template files (project scaffolds, conventions,
// knowledgebase, and helper templates) embedded into the harness binary as a
// deterministic, unencrypted zip archive.
//
// The embedded paths mirror the on-disk structure under internal/harness/tpl/.
// For example, the file "project/configs/mb-apiserver.yaml" on disk is accessed
// as "/project/configs/mb-apiserver.yaml" in the embedded filesystem.
//
// All callers MUST use paths with a leading "/" (e.g., "/project/go.mod").
//
// A plain //go:embed of the template tree is not possible: project/ contains
// template .go files shielded by a nested go.mod, and there are file symlinks.
// The archive is therefore produced by internal/harness/tplgen.
//
// Regenerate the embedded data after changing template files:
//
//	go generate ./internal/harness/tplgen/...
package tpl

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/fatih/color"

	"code.feizaonet.com/ai/harness/internal/harness/tplgen"
)

// FS is the public embedded filesystem.
var FS fs.FS = mustNewFS()

func mustNewFS() fs.FS {
	zr, err := zip.NewReader(bytes.NewReader(tplgen.Assets), int64(len(tplgen.Assets)))
	if err != nil {
		panic(fmt.Sprintf("tpl: invalid embedded assets.zip: %v", err))
	}
	return &zipFS{zr: zr}
}

// zipFS adapts a zip.Reader to the leading-"/" path convention used by all
// template callers. zip entry names have no leading slash and use "." as the
// root; zipName bridges the two forms.
type zipFS struct {
	zr *zip.Reader
}

// zipName normalizes the public leading-"/" form to an fs.ValidPath name.
// It mirrors the old asset container's CleanPath: ".." cannot escape the root.
// Known difference: names that are invalid for fs.ValidPath (e.g. containing
// NUL) return fs.ErrInvalid rather than the old fs.ErrNotExist.
func zipName(name string) string {
	if name == "" {
		return "."
	}
	clean := path.Clean("/" + strings.TrimPrefix(name, "/"))
	if clean == "/" || clean == "." {
		return "."
	}
	return clean[1:]
}

// Open implements fs.FS.
func (z *zipFS) Open(name string) (fs.File, error) {
	f, err := z.zr.Open(zipName(name))
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.IsDir() {
		return &dirFile{File: f, info: fixedInfo{info}}, nil
	}
	return &file{File: f, info: fixedInfo{info}}, nil
}

// ReadFile implements fs.ReadFileFS.
func (z *zipFS) ReadFile(name string) ([]byte, error) {
	return fs.ReadFile(z.zr, zipName(name))
}

// ReadDir implements fs.ReadDirFS.
func (z *zipFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(z.zr, zipName(name))
	if err != nil {
		return nil, err
	}
	out := make([]fs.DirEntry, len(entries))
	for i, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		out[i] = dirEntry{info: fixedInfo{info}}
	}
	return out, nil
}

// Stat implements fs.StatFS.
func (z *zipFS) Stat(name string) (fs.FileInfo, error) {
	info, err := fs.Stat(z.zr, zipName(name))
	if err != nil {
		return nil, err
	}
	return fixedInfo{info}, nil
}

// fixedInfo reproduces the metadata the old container reported: directories are
// always 0755, files keep their permission bits (falling back to 0644), and
// modification times are the Unix epoch.
type fixedInfo struct {
	fs.FileInfo
}

func (i fixedInfo) Mode() fs.FileMode {
	if i.FileInfo.IsDir() {
		return fs.ModeDir | 0o755
	}
	if perm := i.FileInfo.Mode().Perm(); perm != 0 {
		return perm
	}
	return 0o644
}

func (i fixedInfo) ModTime() time.Time { return time.Unix(0, 0) }

type dirEntry struct {
	info fs.FileInfo
}

func (e dirEntry) Name() string               { return e.info.Name() }
func (e dirEntry) IsDir() bool                { return e.info.IsDir() }
func (e dirEntry) Type() fs.FileMode          { return e.info.Mode().Type() }
func (e dirEntry) Info() (fs.FileInfo, error) { return e.info, nil }

type file struct {
	fs.File
	info fs.FileInfo
}

func (f *file) Stat() (fs.FileInfo, error) { return f.info, nil }

type dirFile struct {
	fs.File
	info fs.FileInfo
}

func (d *dirFile) Stat() (fs.FileInfo, error) { return d.info, nil }

func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	r, ok := d.File.(fs.ReadDirFile)
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: d.info.Name(), Err: fs.ErrInvalid}
	}
	entries, err := r.ReadDir(n)
	if err != nil {
		return entries, err
	}
	out := make([]fs.DirEntry, len(entries))
	for i, entry := range entries {
		info, ierr := entry.Info()
		if ierr != nil {
			return nil, ierr
		}
		out[i] = dirEntry{info: fixedInfo{info}}
	}
	return out, nil
}

// --- Public accessor functions -------------------------------------------------
//
// All of the following functions preserve the pre-existing API surface. They
// delegate to FS or standard library helpers.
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
