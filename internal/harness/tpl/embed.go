// Package tpl holds all template files (project scaffolds, conventions,
// knowledgebase, and helper templates) embedded into the harness binary as an
// encrypted container.
//
// The embedded paths mirror the on-disk structure under internal/harness/tpl/.
// For example, the file "project/configs/mb-apiserver.yaml" on disk is accessed
// as "/project/configs/mb-apiserver.yaml" in the embedded filesystem.
//
// All callers MUST use paths with a leading "/" (e.g., "/project/go.mod").
//
// The container is decrypted lazily: importing this package does not fetch a
// key or decrypt anything. The first ReadFile/ReadDir/Stat triggers the
// configured asset.KeyProvider. Development builds use deterministic
// development keys; release builds refuse to decrypt unless a key source is
// configured (see docs/security.md).
//
// Regenerate the embedded data after changing template files:
//
//	go generate ./internal/harness/tplgen/...
package tpl

import (
	"fmt"
	"io"
	"io/fs"

	"github.com/fatih/color"

	"code.feizaonet.com/ai/harness/internal/harness/asset"
	"code.feizaonet.com/ai/harness/internal/harness/tplgen"
)

// FS is the public embedded filesystem.
var FS fs.FS = mustNewAssetFS()

func mustNewAssetFS() fs.FS {
	fsys, err := asset.New(tplgen.Assets, asset.DefaultKeyProvider())
	if err != nil {
		panic(fmt.Sprintf("asset: failed to initialize embedded filesystem: %v", err))
	}
	return fsys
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
