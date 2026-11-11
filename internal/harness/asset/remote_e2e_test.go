// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset_test

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/asset"
	"code.feizaonet.com/ai/harness/internal/harness/assetgen"
)

// TestRemoteProviderDecryptsContainer exercises the full path: the server
// wraps bundle keys to the device key, the provider unwraps them, and the
// encrypted filesystem returns plaintext.
func TestRemoteProviderDecryptsContainer(t *testing.T) {
	device, err := asset.LoadOrCreateDeviceKey(filepath.Join(t.TempDir(), "device.pem"))
	if err != nil {
		t.Fatalf("LoadOrCreateDeviceKey: %v", err)
	}

	manifestKey := randomBytes(t, 32)
	bundleKeys := map[string][]byte{
		"misc":                  randomBytes(t, 32),
		"knowledge:conventions": randomBytes(t, 32),
	}

	var buildNonce [16]byte
	copy(buildNonce[:], "0123456789abcdef")
	container, err := assetgen.Build([]assetgen.Source{
		{Path: "/a.txt", Mode: 0o644, Data: []byte("alpha")},
		{Path: "/knowledgebase/conventions/coding.md", Mode: 0o644, Data: []byte("rules")},
	}, asset.NewStaticProvider(manifestKey, bundleKeys), assetgen.Options{BuildNonce: buildNonce})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Bundles         []string `json:"bundles"`
			IncludeManifest bool     `json:"include_manifest"`
			DevicePublicKey string   `json:"device_public_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		type wrappedResponse struct {
			Bundle     string `json:"bundle"`
			KeyID      string `json:"key_id"`
			WrappedKey struct {
				EPK        string `json:"epk"`
				Nonce      string `json:"nonce"`
				Ciphertext string `json:"ciphertext"`
			} `json:"wrapped_key"`
			TTLSeconds int `json:"ttl_seconds"`
		}
		response := struct {
			Keys        []wrappedResponse `json:"keys"`
			ManifestKey *wrappedResponse  `json:"manifest_key,omitempty"`
		}{}

		makeKey := func(label string, key []byte) wrappedResponse {
			epk, nonce, ciphertext := wrapForDevice(t, request.DevicePublicKey, key, label)
			out := wrappedResponse{Bundle: label, KeyID: "k1", TTLSeconds: 60}
			out.WrappedKey.EPK = epk
			out.WrappedKey.Nonce = nonce
			out.WrappedKey.Ciphertext = ciphertext
			return out
		}
		if request.IncludeManifest {
			key := makeKey("manifest", manifestKey)
			response.ManifestKey = &key
		}
		for _, bundle := range request.Bundles {
			response.Keys = append(response.Keys, makeKey(bundle, bundleKeys[bundle]))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	provider, err := asset.NewRemoteProvider(asset.RemoteConfig{
		Endpoint: server.URL,
		Device:   device,
	})
	if err != nil {
		t.Fatalf("NewRemoteProvider: %v", err)
	}
	fsys, err := asset.New(container, provider)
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

func wrapForDevice(t *testing.T, clientPublicKeyB64 string, key []byte, label string) (string, string, string) {
	t.Helper()
	publicBytes, err := base64.StdEncoding.DecodeString(clientPublicKeyB64)
	if err != nil {
		t.Fatalf("decode public key: %v", err)
	}
	clientPublic, err := ecdh.X25519().NewPublicKey(publicBytes)
	if err != nil {
		t.Fatalf("client public key: %v", err)
	}
	ephemeral, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ephemeral key: %v", err)
	}
	shared, err := ephemeral.ECDH(clientPublic)
	if err != nil {
		t.Fatalf("ECDH: %v", err)
	}
	derived, err := hkdf.Key(sha256.New, shared, nil, "onexai asset key\x00"+label, 32)
	if err != nil {
		t.Fatalf("hkdf: %v", err)
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		t.Fatalf("aes: %v", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatalf("gcm: %v", err)
	}
	nonce := randomBytes(t, gcm.NonceSize())
	ciphertext := gcm.Seal(nil, nonce, key, []byte(label))
	return base64.StdEncoding.EncodeToString(ephemeral.PublicKey().Bytes()),
		base64.StdEncoding.EncodeToString(nonce),
		base64.StdEncoding.EncodeToString(ciphertext)
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	out := make([]byte, n)
	if _, err := rand.Read(out); err != nil {
		t.Fatalf("rand: %v", err)
	}
	return out
}
