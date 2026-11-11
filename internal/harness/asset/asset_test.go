// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset_test

import (
	"bytes"
	"io/fs"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/asset"
	"code.feizaonet.com/ai/harness/internal/harness/assetgen"
)

func TestContainerRoundTrip(t *testing.T) {
	sources := []assetgen.Source{
		{Path: "/a.txt", Mode: 0o644, Data: []byte("alpha")},
		{Path: "/dir/b.txt", Mode: 0o600, Data: []byte("beta beta beta")},
		{Path: "/empty.txt", Mode: 0o644, Data: nil},
	}
	provider := assetgen.DevProvider()
	container, err := assetgen.Build(sources, provider, assetgen.Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	fsys, err := asset.New(container, provider)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	for _, source := range sources {
		got, err := fs.ReadFile(fsys, source.Path)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", source.Path, err)
		}
		if !bytes.Equal(got, source.Data) {
			t.Fatalf("ReadFile(%s) = %q, want %q", source.Path, got, source.Data)
		}
	}

	info, err := fs.Stat(fsys, "/dir/b.txt")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
	if info.Size() != int64(len("beta beta beta")) {
		t.Fatalf("size = %d", info.Size())
	}

	entries, err := fs.ReadDir(fsys, "/")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	names := make(map[string]bool, len(entries))
	for _, entry := range entries {
		names[entry.Name()] = entry.IsDir()
	}
	if dir, ok := names["dir"]; !ok || !dir {
		t.Fatalf("root entries missing dir: %v", names)
	}
	if _, ok := names["a.txt"]; !ok {
		t.Fatalf("root entries missing a.txt: %v", names)
	}

	var walked []string
	if err := fs.WalkDir(fsys, "/", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		walked = append(walked, path)
		return nil
	}); err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
	if len(walked) < 5 {
		t.Fatalf("WalkDir returned %d paths: %v", len(walked), walked)
	}
}

func TestContainerDeterministic(t *testing.T) {
	sources := []assetgen.Source{
		{Path: "/a.txt", Mode: 0o644, Data: []byte("alpha")},
		{Path: "/b.txt", Mode: 0o644, Data: []byte("beta")},
	}
	provider := assetgen.DevProvider()
	var buildNonce [16]byte
	copy(buildNonce[:], "0123456789abcdef")

	first, err := assetgen.Build(sources, provider, assetgen.Options{BuildNonce: buildNonce})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	second, err := assetgen.Build(sources, provider, assetgen.Options{BuildNonce: buildNonce})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("build is not deterministic for a fixed nonce")
	}
}

func TestContainerRejectsTamperedPayload(t *testing.T) {
	provider := assetgen.DevProvider()
	container, err := assetgen.Build([]assetgen.Source{
		{Path: "/a.txt", Mode: 0o644, Data: []byte("alpha")},
	}, provider, assetgen.Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	header, err := asset.ParseHeader(container)
	if err != nil {
		t.Fatalf("ParseHeader: %v", err)
	}
	container[asset.HeaderSize+int(header.ManifestLen)] ^= 0xff

	fsys, err := asset.New(container, provider)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := fs.ReadFile(fsys, "/a.txt"); err == nil {
		t.Fatal("tampered payload decrypted without error")
	}
}

func TestContainerRejectsWrongManifestKey(t *testing.T) {
	provider := assetgen.DevProvider()
	container, err := assetgen.Build([]assetgen.Source{
		{Path: "/a.txt", Mode: 0o644, Data: []byte("alpha")},
	}, provider, assetgen.Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	wrong := asset.NewStaticProvider(bytes.Repeat([]byte{0x42}, 32), nil)
	fsys, err := asset.New(container, wrong)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := fs.ReadFile(fsys, "/a.txt"); err == nil {
		t.Fatal("wrong manifest key decrypted without error")
	}
}
