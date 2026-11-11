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
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"code.feizaonet.com/ai/harness/internal/harness/securemem"
)

// DeviceKeyFileName is the X25519 key used to unwrap asset keys.
const DeviceKeyFileName = "onex-asset-key.pem"

// WrappedKey is one key wrapped to a device public key with ECDH-ES.
//
// The server derives the shared secret with its ephemeral X25519 key, then
// HKDF-SHA256 (info = "onexai asset key\x00" + label) and AES-256-GCM. The
// label is "manifest" for the manifest key and the bundle name otherwise.
type WrappedKey struct {
	EphemeralPublicKey []byte
	Nonce              []byte
	Ciphertext         []byte
}

// DeviceKey is the X25519 key pair a machine registers with the key service.
// The private half never leaves the local file.
type DeviceKey struct {
	priv *ecdh.PrivateKey
}

// DefaultDeviceKeyPath returns ~/.harness/onex-asset-key.pem.
func DefaultDeviceKeyPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".harness", DeviceKeyFileName), nil
}

// LoadOrCreateDeviceKey reads the device key at path, generating one if it
// does not exist. The file is written 0600 and tightened on every load.
func LoadOrCreateDeviceKey(path string) (*DeviceKey, error) {
	if path == "" {
		defaultPath, err := DefaultDeviceKeyPath()
		if err != nil {
			return nil, err
		}
		path = defaultPath
	}

	body, err := os.ReadFile(path)
	switch {
	case err == nil:
		key, err := parseDeviceKey(body)
		if err != nil {
			return nil, err
		}
		_ = os.Chmod(path, 0o600)
		return key, nil
	case !errors.Is(err, os.ErrNotExist):
		return nil, fmt.Errorf("asset: read device key %s: %w", path, err)
	}

	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("asset: generate device key: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("asset: marshal device key: %w", err)
	}
	body = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})

	if err := writeKeyFile(path, body); err != nil {
		if errors.Is(err, os.ErrExist) {
			// Another process won the race; use its key.
			body, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil, readErr
			}
			return parseDeviceKey(body)
		}
		return nil, err
	}
	return &DeviceKey{priv: priv}, nil
}

func parseDeviceKey(body []byte) (*DeviceKey, error) {
	block, _ := pem.Decode(body)
	if block == nil {
		return nil, errors.New("asset: device key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("asset: parse device key: %w", err)
	}
	priv, ok := parsed.(*ecdh.PrivateKey)
	if !ok || priv.Curve() != ecdh.X25519() {
		return nil, errors.New("asset: device key is not an X25519 private key")
	}
	return &DeviceKey{priv: priv}, nil
}

func writeKeyFile(path string, body []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".key-*")
	if err != nil {
		return err
	}
	tmp := file.Name()
	if _, err := file.Write(body); err != nil {
		_ = file.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// PublicKey returns the 32-byte X25519 public key.
func (k *DeviceKey) PublicKey() []byte { return k.priv.PublicKey().Bytes() }

// JWKThumbprint returns the RFC 7638 thumbprint of an X25519 public key.
func JWKThumbprint(publicKey []byte) string {
	x := base64.RawURLEncoding.EncodeToString(publicKey)
	jwk := fmt.Sprintf(`{"crv":"X25519","kty":"OKP","x":"%s"}`, x)
	sum := sha256.Sum256([]byte(jwk))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// JWKThumbprint returns the RFC 7638 thumbprint of this device's public key.
func (k *DeviceKey) JWKThumbprint() string { return JWKThumbprint(k.PublicKey()) }

// Unwrap decrypts one key wrapped to this device. label is "manifest" or the
// bundle name and is authenticated as AAD.
func (k *DeviceKey) Unwrap(wrapped WrappedKey, label string) ([]byte, error) {
	ephemeral, err := ecdh.X25519().NewPublicKey(wrapped.EphemeralPublicKey)
	if err != nil {
		return nil, fmt.Errorf("asset: invalid wrapped-key public key: %w", err)
	}
	shared, err := k.priv.ECDH(ephemeral)
	if err != nil {
		return nil, fmt.Errorf("asset: ECDH: %w", err)
	}
	key, err := wrappingKey(shared, label)
	if err != nil {
		return nil, err
	}
	defer securemem.Zero(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(wrapped.Nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("asset: wrapped-key nonce is %d bytes, want %d", len(wrapped.Nonce), gcm.NonceSize())
	}
	plaintext, err := gcm.Open(nil, wrapped.Nonce, wrapped.Ciphertext, []byte(label))
	if err != nil {
		return nil, fmt.Errorf("asset: unwrap key for %q: %w", label, err)
	}
	return plaintext, nil
}

func wrappingKey(shared []byte, label string) ([]byte, error) {
	key, err := hkdf.Key(sha256.New, shared, nil, "onexai asset key\x00"+label, 32)
	if err != nil {
		return nil, fmt.Errorf("asset: derive wrapped-key key: %w", err)
	}
	return key, nil
}

// WrapKey wraps a 32-byte data key to a device X25519 public key. It is the
// server half of DeviceKey.Unwrap and is used by the local key service and by
// tests.
func WrapKey(devicePublicKey, key []byte, label string) (WrappedKey, error) {
	if len(key) != 32 {
		return WrappedKey{}, fmt.Errorf("asset: key is %d bytes, want 32", len(key))
	}
	public, err := ecdh.X25519().NewPublicKey(devicePublicKey)
	if err != nil {
		return WrappedKey{}, fmt.Errorf("asset: invalid device public key: %w", err)
	}
	ephemeral, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return WrappedKey{}, fmt.Errorf("asset: generate ephemeral key: %w", err)
	}
	shared, err := ephemeral.ECDH(public)
	if err != nil {
		return WrappedKey{}, fmt.Errorf("asset: ECDH: %w", err)
	}
	derived, err := wrappingKey(shared, label)
	if err != nil {
		return WrappedKey{}, err
	}
	defer securemem.Zero(derived)

	block, err := aes.NewCipher(derived)
	if err != nil {
		return WrappedKey{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return WrappedKey{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return WrappedKey{}, err
	}
	ciphertext := gcm.Seal(nil, nonce, key, []byte(label))
	return WrappedKey{
		EphemeralPublicKey: ephemeral.PublicKey().Bytes(),
		Nonce:              nonce,
		Ciphertext:         ciphertext,
	}, nil
}
