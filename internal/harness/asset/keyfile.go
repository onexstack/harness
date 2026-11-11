// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
)

// keyFile is the on-disk key bundle format. Keys are base64 (standard
// encoding) and must be 32 bytes.
//
//	{
//	  "manifest": "...",
//	  "bundles": { "scaffold:project": "...", "knowledge:conventions": "..." }
//	}
type keyFile struct {
	Manifest string            `json:"manifest"`
	Bundles  map[string]string `json:"bundles"`
}

// FileProvider is a KeyProvider backed by a JSON key file. It is used for
// local release testing and by the container generator; production release
// builds will use the remote key service.
type FileProvider struct {
	manifest []byte
	bundles  map[string][]byte
}

// NewStaticProvider builds a provider from in-memory keys. It is used by the
// container generator and by tests.
func NewStaticProvider(manifest []byte, bundles map[string][]byte) *FileProvider {
	provider := &FileProvider{
		manifest: clone(manifest),
		bundles:  make(map[string][]byte, len(bundles)),
	}
	for name, key := range bundles {
		provider.bundles[name] = clone(key)
	}
	return provider
}

// LoadKeyFile reads and validates a key file.
func LoadKeyFile(path string) (*FileProvider, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("asset: read key file %s: %w", path, err)
	}
	var kf keyFile
	if err := json.Unmarshal(data, &kf); err != nil {
		return nil, fmt.Errorf("asset: parse key file %s: %w", path, err)
	}
	manifest, err := decodeKey(kf.Manifest)
	if err != nil {
		return nil, fmt.Errorf("asset: manifest key: %w", err)
	}
	bundles := make(map[string][]byte, len(kf.Bundles))
	for name, encoded := range kf.Bundles {
		key, err := decodeKey(encoded)
		if err != nil {
			return nil, fmt.Errorf("asset: key for %q: %w", name, err)
		}
		bundles[name] = key
	}
	return &FileProvider{manifest: manifest, bundles: bundles}, nil
}

func decodeKey(encoded string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("base64: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("key is %d bytes, want 32", len(key))
	}
	return key, nil
}

// ManifestKey implements KeyProvider.
func (p *FileProvider) ManifestKey() ([]byte, error) {
	return clone(p.manifest), nil
}

// Key implements KeyProvider.
func (p *FileProvider) Key(bundle string) ([]byte, error) {
	key, ok := p.bundles[bundle]
	if !ok {
		return nil, fmt.Errorf("asset: no key for bundle %q", bundle)
	}
	return clone(key), nil
}

func clone(b []byte) []byte {
	out := make([]byte, len(b))
	copy(out, b)
	return out
}
