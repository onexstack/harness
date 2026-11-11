// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build release && public

package asset_test

import (
	"bytes"
	"io/fs"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/asset"
	"code.feizaonet.com/ai/harness/internal/harness/assetgen"
)

// TestPublicDefaultProviderDecryptsDevContainer pins the policy of the
// `public` build tag: the freely distributed CLI embeds the development-key
// container and must decrypt it with no configuration, because the user who
// downloads the artifact has no key file.
func TestPublicDefaultProviderDecryptsDevContainer(t *testing.T) {
	t.Setenv("HARNESS_ASSET_KEY_ENDPOINT", "")
	t.Setenv("HARNESS_ASSET_KEYS", "")

	want := []byte("public artifact body")
	container, err := assetgen.Build([]assetgen.Source{
		{Path: "/project/go.mod", Mode: 0o644, Data: want},
	}, assetgen.DevProvider(), assetgen.Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	fsys, err := asset.New(container, asset.DefaultKeyProvider())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	got, err := fs.ReadFile(fsys, "/project/go.mod")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile = %q, want %q", got, want)
	}
}
