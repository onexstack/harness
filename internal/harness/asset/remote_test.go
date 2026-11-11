// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestRemoteProviderFetchesAndCachesKeys(t *testing.T) {
	device, err := LoadOrCreateDeviceKey(filepath.Join(t.TempDir(), "device.pem"))
	if err != nil {
		t.Fatalf("LoadOrCreateDeviceKey: %v", err)
	}

	manifestDEK := randomKey(t)
	bundleDEK := randomKey(t)
	var calls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		var request remoteRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if request.DeviceKeyAlg != "X25519" || request.DevicePublicKey == "" {
			t.Errorf("request does not carry an X25519 device key: %+v", request)
		}
		if request.DeviceJKT != device.JWKThumbprint() {
			t.Errorf("device_jkt = %q, want %q", request.DeviceJKT, device.JWKThumbprint())
		}

		response := remoteResponse{}
		if request.IncludeManifest {
			wrapped := wrapKey(t, request.DevicePublicKey, manifestDEK, "manifest")
			response.ManifestKey = &remoteKey{Bundle: "manifest", KeyID: "k1", WrappedKey: wrapped, TTLSeconds: 60}
		}
		for _, bundle := range request.Bundles {
			wrapped := wrapKey(t, request.DevicePublicKey, bundleDEK, bundle)
			response.Keys = append(response.Keys, remoteKey{
				Bundle: bundle, KeyID: "k1", WrappedKey: wrapped, TTLSeconds: 60,
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	provider, err := NewRemoteProvider(RemoteConfig{
		Endpoint: server.URL,
		Device:   device,
		Authorization: func() (string, error) {
			return "Bearer test-token", nil
		},
	})
	if err != nil {
		t.Fatalf("NewRemoteProvider: %v", err)
	}

	got, err := provider.Key("scaffold:project")
	if err != nil {
		t.Fatalf("Key: %v", err)
	}
	if string(got) != string(bundleDEK) {
		t.Fatal("bundle key does not match")
	}

	manifest, err := provider.ManifestKey()
	if err != nil {
		t.Fatalf("ManifestKey: %v", err)
	}
	if string(manifest) != string(manifestDEK) {
		t.Fatal("manifest key does not match")
	}

	if _, err := provider.Key("scaffold:project"); err != nil {
		t.Fatalf("cached Key: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("key service calls = %d, want 2 (one bundle, one manifest)", calls.Load())
	}
}

func TestRemoteProviderReportsServerFailure(t *testing.T) {
	device, err := LoadOrCreateDeviceKey(filepath.Join(t.TempDir(), "device.pem"))
	if err != nil {
		t.Fatalf("LoadOrCreateDeviceKey: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not entitled", http.StatusForbidden)
	}))
	defer server.Close()

	provider, err := NewRemoteProvider(RemoteConfig{Endpoint: server.URL, Device: device})
	if err != nil {
		t.Fatalf("NewRemoteProvider: %v", err)
	}
	if _, err := provider.Key("scaffold:project"); err == nil {
		t.Fatal("a 403 response must not produce a key")
	}
}

func TestDeviceKeyPersistsAndThumbprintIsStable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "device.pem")
	first, err := LoadOrCreateDeviceKey(path)
	if err != nil {
		t.Fatalf("first load: %v", err)
	}
	second, err := LoadOrCreateDeviceKey(path)
	if err != nil {
		t.Fatalf("second load: %v", err)
	}
	if string(first.PublicKey()) != string(second.PublicKey()) {
		t.Fatal("device key changed across loads")
	}
	if first.JWKThumbprint() != second.JWKThumbprint() {
		t.Fatal("thumbprint changed across loads")
	}
}

func TestUnwrapRejectsWrongLabel(t *testing.T) {
	device, err := LoadOrCreateDeviceKey(filepath.Join(t.TempDir(), "device.pem"))
	if err != nil {
		t.Fatalf("LoadOrCreateDeviceKey: %v", err)
	}
	wrapped := wrapKey(t, base64.StdEncoding.EncodeToString(device.PublicKey()), randomKey(t), "scaffold:project")
	decoded, err := decodeWrapped(wrapped)
	if err != nil {
		t.Fatalf("decodeWrapped: %v", err)
	}
	if _, err := device.Unwrap(decoded, "knowledge:conventions"); err == nil {
		t.Fatal("a key wrapped for one bundle must not unwrap under another")
	}
}

func randomKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("rand: %v", err)
	}
	return key
}

// wrapKey mirrors the server side of the contract: ECDH-ES to the device's
// X25519 public key, HKDF-SHA256 with the label, then AES-256-GCM.
func wrapKey(t *testing.T, clientPublicKeyB64 string, dek []byte, label string) remoteWrapped {
	t.Helper()
	publicBytes, err := base64.StdEncoding.DecodeString(clientPublicKeyB64)
	if err != nil {
		t.Fatalf("decode client key: %v", err)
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
	key, err := hkdf.Key(sha256.New, shared, nil, "onexai asset key\x00"+label, 32)
	if err != nil {
		t.Fatalf("hkdf: %v", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatalf("aes: %v", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatalf("gcm: %v", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("nonce: %v", err)
	}
	ciphertext := gcm.Seal(nil, nonce, dek, []byte(label))
	return remoteWrapped{
		EPK:        base64.StdEncoding.EncodeToString(ephemeral.PublicKey().Bytes()),
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}
}
