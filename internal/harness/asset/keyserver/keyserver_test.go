// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package keyserver_test

import (
	"bytes"
	"crypto/rand"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/asset"
	"code.feizaonet.com/ai/harness/internal/harness/asset/keyserver"
	"code.feizaonet.com/ai/harness/internal/harness/assetgen"
)

func TestKeyserverDecryptsContainer(t *testing.T) {
	device, err := asset.LoadOrCreateDeviceKey(filepath.Join(t.TempDir(), "device.pem"))
	if err != nil {
		t.Fatalf("LoadOrCreateDeviceKey: %v", err)
	}

	manifestKey := random(t, 32)
	bundleKey := random(t, 32)
	provider := asset.NewStaticProvider(manifestKey, map[string][]byte{
		"knowledge:conventions": bundleKey,
	})

	var buildNonce [16]byte
	copy(buildNonce[:], "0123456789abcdef")
	container, err := assetgen.Build([]assetgen.Source{
		{Path: "/knowledgebase/conventions/coding.md", Mode: 0o644, Data: []byte("rules")},
	}, provider, assetgen.Options{BuildNonce: buildNonce})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	handler, err := keyserver.Handler(keyserver.Config{
		Provider: provider,
		Token:    "test-token",
		TTL:      time.Minute,
	})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()

	remote, err := asset.NewRemoteProvider(asset.RemoteConfig{
		Endpoint: server.URL,
		Device:   device,
		Authorization: func() (string, error) {
			return "Bearer test-token", nil
		},
	})
	if err != nil {
		t.Fatalf("NewRemoteProvider: %v", err)
	}
	fsys, err := asset.New(container, remote)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	got, err := fs.ReadFile(fsys, "/knowledgebase/conventions/coding.md")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "rules" {
		t.Fatalf("plaintext = %q", got)
	}
}

func TestKeyserverRejectsUnauthorizedAndUnknownBundles(t *testing.T) {
	device, err := asset.LoadOrCreateDeviceKey(filepath.Join(t.TempDir(), "device.pem"))
	if err != nil {
		t.Fatalf("LoadOrCreateDeviceKey: %v", err)
	}
	provider := asset.NewStaticProvider(random(t, 32), map[string][]byte{
		"scaffold:project": random(t, 32),
	})
	handler, err := keyserver.Handler(keyserver.Config{Provider: provider, Token: "test-token"})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()

	resp, err := http.Post(server.URL, "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatalf("unauthenticated request: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}

	remote, err := asset.NewRemoteProvider(asset.RemoteConfig{
		Endpoint: server.URL,
		Device:   device,
		Authorization: func() (string, error) {
			return "Bearer test-token", nil
		},
	})
	if err != nil {
		t.Fatalf("NewRemoteProvider: %v", err)
	}
	if _, err := remote.Key("missing:bundle"); err == nil {
		t.Fatal("an unknown bundle must not return a key")
	}
}

func random(t *testing.T, n int) []byte {
	t.Helper()
	out := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, out); err != nil {
		t.Fatalf("rand: %v", err)
	}
	return out
}
