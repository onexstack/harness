// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset

import (
	"bytes"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
)

// CleanPath normalizes a filesystem path to the leading-slash form used by the
// container. It never allows the result to escape the root.
func CleanPath(name string) string {
	if name == "" {
		return "/"
	}
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	name = path.Clean(name)
	if name == "." {
		return "/"
	}
	return name
}

// Open implements fs.FS.
func (f *FS) Open(name string) (fs.File, error) {
	if err := f.ensure(); err != nil {
		return nil, err
	}
	clean := CleanPath(name)
	if entry, ok := f.files[clean]; ok {
		data, err := f.readFile(clean)
		if err != nil {
			return nil, err
		}
		return &fileHandle{
			Reader: bytes.NewReader(data),
			info: fileInfo{
				name: path.Base(clean),
				size: int64(len(data)),
				mode: fs.FileMode(entry.Mode),
			},
		}, nil
	}
	if entries, ok := f.dirs[clean]; ok {
		return &dirHandle{
			name:    clean,
			entries: entries,
			info:    fileInfo{name: path.Base(clean), dir: true},
		}, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// ReadFile implements fs.ReadFileFS.
func (f *FS) ReadFile(name string) ([]byte, error) {
	return f.readFile(CleanPath(name))
}

// ReadDir implements fs.ReadDirFS.
func (f *FS) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := f.ensure(); err != nil {
		return nil, err
	}
	clean := CleanPath(name)
	entries, ok := f.dirs[clean]
	if !ok {
		if _, isFile := f.files[clean]; isFile {
			return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
		}
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	out := make([]fs.DirEntry, len(entries))
	copy(out, entries)
	return out, nil
}

// Stat implements fs.StatFS.
func (f *FS) Stat(name string) (fs.FileInfo, error) {
	if err := f.ensure(); err != nil {
		return nil, err
	}
	clean := CleanPath(name)
	if entry, ok := f.files[clean]; ok {
		return fileInfo{
			name: path.Base(clean),
			size: entry.Size,
			mode: fs.FileMode(entry.Mode),
		}, nil
	}
	if _, ok := f.dirs[clean]; ok {
		return fileInfo{name: path.Base(clean), dir: true}, nil
	}
	return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
}

type fileInfo struct {
	name string
	size int64
	mode fs.FileMode
	dir  bool
}

func (i fileInfo) Name() string {
	if i.name == "" {
		return "/"
	}
	return i.name
}

func (i fileInfo) Size() int64 { return i.size }

func (i fileInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o755
	}
	if i.mode == 0 {
		return 0o644
	}
	return i.mode
}

func (i fileInfo) ModTime() time.Time { return time.Unix(0, 0) }

func (i fileInfo) IsDir() bool { return i.dir }

func (i fileInfo) Sys() any { return nil }

type dirEntry struct {
	info fileInfo
}

func (e *dirEntry) Name() string               { return e.info.Name() }
func (e *dirEntry) IsDir() bool                { return e.info.IsDir() }
func (e *dirEntry) Type() fs.FileMode          { return e.info.Mode().Type() }
func (e *dirEntry) Info() (fs.FileInfo, error) { return e.info, nil }

type fileHandle struct {
	*bytes.Reader
	info fileInfo
}

func (f *fileHandle) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *fileHandle) Close() error               { return nil }

type dirHandle struct {
	name    string
	entries []fs.DirEntry
	offset  int
	info    fileInfo
}

func (d *dirHandle) Read([]byte) (int, error) { return 0, fs.ErrInvalid }
func (d *dirHandle) Close() error             { return nil }
func (d *dirHandle) Stat() (fs.FileInfo, error) {
	return d.info, nil
}

// ReadDir implements fs.ReadDirFile. A negative or zero n returns everything
// that remains, matching the io/fs convention.
func (d *dirHandle) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		out := d.entries[d.offset:]
		d.offset = len(d.entries)
		return out, nil
	}
	if d.offset >= len(d.entries) {
		return nil, io.EOF
	}
	end := min(d.offset+n, len(d.entries))
	out := d.entries[d.offset:end]
	d.offset = end
	return out, nil
}
