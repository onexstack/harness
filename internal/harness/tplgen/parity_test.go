// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tplgen_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/tpl"
	"code.feizaonet.com/ai/harness/internal/harness/tplgen"
)

// TestTemplateFSContents locks in the filesystem contract every template
// consumer relies on: leading-"/" paths, writable file modes, dot-basename
// filtering, and the presence of the files that plain //go:embed cannot
// express (nested go.mod, dot-directories, underscore files, symlink targets).
func TestTemplateFSContents(t *testing.T) {
	content, err := tpl.ReadFile("/keep.tpl")
	if err != nil {
		t.Fatalf("read /keep.tpl: %v", err)
	}
	if len(content) == 0 {
		t.Fatal("/keep.tpl is empty")
	}

	goMod, err := tpl.ReadFile("/project/go.mod")
	if err != nil {
		t.Fatalf("read /project/go.mod: %v", err)
	}
	if !strings.Contains(string(goMod), "module") {
		firstLine, _, _ := strings.Cut(string(goMod), "\n")
		t.Fatalf("/project/go.mod does not look like a go.mod: %q", firstLine)
	}
	if _, err := tpl.ReadFile("/project/declserver/go.mod"); err != nil {
		t.Fatalf("read /project/declserver/go.mod: %v", err)
	}

	files := map[string]bool{}
	err = tpl.WalkDir("/", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !strings.HasPrefix(path, "/") {
			t.Errorf("walk path %q does not keep the leading slash", path)
		}
		if !entry.IsDir() {
			files[path] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk /: %v", err)
	}

	for _, want := range []string{
		"/project/go.mod",
		"/project/declserver/go.mod",
		"/console/workspace/packages/ui/.storybook/main.ts",
		"/console/workspace/packages/ui/src/styles/_variables.scss",
		"/project/examples/mcpserver/test-mcpserver.sh",
	} {
		if !files[want] {
			t.Errorf("walk is missing %q", want)
		}
	}
	for _, unwanted := range []string{
		"/project/.air.toml",
		"/project/docs/images/.keep",
		"/embed.go",
	} {
		if files[unwanted] {
			t.Errorf("walk unexpectedly contains %q", unwanted)
		}
	}

	for _, tc := range []struct {
		path string
		perm fs.FileMode
	}{
		{"/project/go.mod", 0o644},
		{"/project/examples/mcpserver/test-mcpserver.sh", 0o755},
		{"/project/pkg/api/mcpserver/v1/post.proto", 0o644}, // formerly a 0777 symlink
	} {
		info, err := tpl.Stat(tc.path)
		if err != nil {
			t.Fatalf("stat %s: %v", tc.path, err)
		}
		if info.IsDir() {
			t.Errorf("%s is a directory", tc.path)
		}
		if got := info.Mode().Perm(); got != tc.perm {
			t.Errorf("%s mode = %o, want %o", tc.path, got, tc.perm)
		}
	}

	projectInfo, err := tpl.Stat("/project")
	if err != nil {
		t.Fatalf("stat /project: %v", err)
	}
	if !projectInfo.IsDir() {
		t.Fatal("/project is not a directory")
	}
	if got := projectInfo.Mode().Perm(); got != 0o755 {
		t.Errorf("/project mode = %o, want 755", got)
	}

	root, err := tpl.Open("/")
	if err != nil {
		t.Fatalf("open /: %v", err)
	}
	defer root.Close()
	if info, err := root.Stat(); err != nil || !info.IsDir() {
		t.Fatalf("root stat = %v, %v; want directory", info, err)
	}

	entries, err := tpl.ReadDir("/")
	if err != nil {
		t.Fatalf("readdir /: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("readdir / returned no entries")
	}

	sub, err := tpl.Sub("project")
	if err != nil {
		t.Fatalf("Sub(project): %v", err)
	}
	if _, err := fs.ReadFile(sub, "go.mod"); err != nil {
		t.Fatalf("read go.mod through Sub(project): %v", err)
	}
	if _, err := tpl.Sub("/project"); err == nil {
		t.Fatal("Sub(/project) unexpectedly succeeded; the old FS rejected leading slashes")
	}

	if _, err := tpl.Stat("/does-not-exist"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("stat missing file = %v, want fs.ErrNotExist", err)
	}
}

// TestEmbeddedZipLayout verifies the archive itself is a plain, unencrypted zip
// with fs.ValidPath-style names.
func TestEmbeddedZipLayout(t *testing.T) {
	zr, err := zip.NewReader(bytes.NewReader(tplgen.Assets), int64(len(tplgen.Assets)))
	if err != nil {
		t.Fatalf("parse assets.zip: %v", err)
	}
	if len(zr.File) < 900 {
		t.Fatalf("assets.zip has only %d entries", len(zr.File))
	}

	seen := make(map[string]struct{}, len(zr.File))
	for _, f := range zr.File {
		name := f.Name
		if strings.HasPrefix(name, "/") {
			t.Errorf("zip entry %q has a leading slash", name)
		}
		if strings.Contains(name, `\`) {
			t.Errorf("zip entry %q uses a backslash", name)
		}
		if strings.HasSuffix(name, "/") {
			t.Errorf("zip entry %q is an explicit directory", name)
		}
		if !fs.ValidPath(name) {
			t.Errorf("zip entry %q is not a valid fs path", name)
		}
		if _, dup := seen[name]; dup {
			t.Errorf("duplicate zip entry %q", name)
		}
		seen[name] = struct{}{}
	}

	if _, ok := seen["embed.go"]; ok {
		t.Fatal("assets.zip contains the tpl adapter source")
	}
}
