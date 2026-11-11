// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package assetgen builds the encrypted asset container consumed by
// internal/harness/asset. It is used by the tplgen generator and by tests.
package assetgen

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/asset"
	"code.feizaonet.com/ai/harness/internal/harness/assetdev"
	"code.feizaonet.com/ai/harness/internal/harness/securemem"
)

// Source is one file to embed.
type Source struct {
	Path string // leading slash, e.g. "/project/go.mod"
	Mode uint32 // full fs.FileMode bits, including ModeSymlink for flattened links
	Data []byte
}

// Options controls container generation.
type Options struct {
	// BuildNonce binds every nonce and AAD to this build. When zero, a random
	// nonce is generated.
	BuildNonce [16]byte
	// KeyID is recorded in the header for future key rotation.
	KeyID [16]byte
}

// NewBuildNonce returns a random build nonce.
func NewBuildNonce() ([16]byte, error) {
	var nonce [16]byte
	_, err := rand.Read(nonce[:])
	return nonce, err
}

// Build encrypts every source and returns the complete container.
func Build(sources []Source, provider asset.KeyProvider, opts Options) ([]byte, error) {
	if provider == nil {
		return nil, fmt.Errorf("assetgen: nil key provider")
	}
	if opts.BuildNonce == ([16]byte{}) {
		nonce, err := NewBuildNonce()
		if err != nil {
			return nil, fmt.Errorf("assetgen: build nonce: %w", err)
		}
		opts.BuildNonce = nonce
	}

	sorted := make([]Source, len(sources))
	copy(sorted, sources)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })

	var payload bytes.Buffer
	entries := make([]asset.ManifestEntry, 0, len(sorted))
	for _, source := range sorted {
		path := asset.CleanPath(source.Path)
		bundle := BundleFor(path)
		plaintext := source.Data
		sum := sha256.Sum256(plaintext)
		sha := hex.EncodeToString(sum[:])

		compressed, err := deflate(plaintext)
		if err != nil {
			return nil, fmt.Errorf("assetgen: deflate %s: %w", path, err)
		}

		key, err := provider.Key(bundle)
		if err != nil {
			return nil, fmt.Errorf("assetgen: key for %s: %w", bundle, err)
		}
		nonce := deriveNonce(key, opts.BuildNonce, path)
		ciphertext, err := seal(key, nonce, compressed, asset.AssetAAD(path, bundle, sha, opts.BuildNonce))
		securemem.Zero(key)
		if err != nil {
			return nil, fmt.Errorf("assetgen: encrypt %s: %w", path, err)
		}

		entries = append(entries, asset.ManifestEntry{
			Path:   path,
			Bundle: bundle,
			Mode:   source.Mode,
			Size:   int64(len(plaintext)),
			Offset: int64(payload.Len()),
			Cipher: int64(len(ciphertext)),
			Nonce:  base64.StdEncoding.EncodeToString(nonce),
			SHA256: sha,
		})
		payload.Write(ciphertext)
	}

	manifestJSON, err := json.Marshal(asset.Manifest{
		Version: int(asset.FormatVersion),
		Entries: entries,
	})
	if err != nil {
		return nil, fmt.Errorf("assetgen: marshal manifest: %w", err)
	}

	manifestKey, err := provider.ManifestKey()
	if err != nil {
		return nil, fmt.Errorf("assetgen: manifest key: %w", err)
	}
	manifestNonce := deriveNonce(manifestKey, opts.BuildNonce, "manifest")
	manifestCipher, err := seal(manifestKey, manifestNonce, manifestJSON, asset.ManifestAAD(opts.BuildNonce))
	securemem.Zero(manifestKey)
	securemem.Zero(manifestJSON)
	if err != nil {
		return nil, fmt.Errorf("assetgen: encrypt manifest: %w", err)
	}

	header := asset.Header{
		Version:     asset.FormatVersion,
		BuildNonce:  opts.BuildNonce,
		KeyID:       opts.KeyID,
		ManifestLen: uint32(len(manifestCipher)),
	}
	copy(header.ManifestNonce[:], manifestNonce)

	out := make([]byte, 0, asset.HeaderSize+len(manifestCipher)+payload.Len())
	out = append(out, header.Marshal()...)
	out = append(out, manifestCipher...)
	out = append(out, payload.Bytes()...)
	return out, nil
}

// BundleFor maps an embedded path to the key bundle it belongs to. The
// generator and the runtime share this mapping through the manifest, so it is
// only needed at build time.
func BundleFor(path string) string {
	switch {
	case strings.HasPrefix(path, "/knowledgebase/conventions/cards/"):
		return "knowledge:cards"
	case strings.HasPrefix(path, "/knowledgebase/conventions/"):
		return "knowledge:conventions"
	case strings.HasPrefix(path, "/knowledgebase/design-patterns/"):
		return "knowledge:design-patterns"
	case strings.HasPrefix(path, "/knowledgebase/"):
		return "knowledge:other"
	case strings.HasPrefix(path, "/project/"):
		return "scaffold:project"
	case strings.HasPrefix(path, "/console/"):
		return "scaffold:console"
	case strings.HasPrefix(path, "/ide/"):
		return "scaffold:ide"
	case strings.HasPrefix(path, "/cmd/"):
		return "scaffold:cmd"
	case strings.HasPrefix(path, "/api/"):
		return "scaffold:api"
	default:
		return "misc"
	}
}

// DevProvider returns the deterministic development key provider. The
// generated container is decryptable by development builds and by public
// release builds (the tag that ships downloaded artifacts); private release
// builds do not link assetdev and fail closed.
func DevProvider() asset.KeyProvider { return devProvider{} }

type devProvider struct{}

func (devProvider) ManifestKey() ([]byte, error) { return assetdev.ManifestKey(), nil }

func (devProvider) Key(bundle string) ([]byte, error) { return assetdev.Key(bundle), nil }

func deriveNonce(key []byte, buildNonce [16]byte, label string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(buildNonce[:])
	mac.Write([]byte{0})
	mac.Write([]byte(label))
	sum := mac.Sum(nil)
	return sum[:12]
}

func seal(key, nonce, plaintext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(nil, nonce, plaintext, aad), nil
}

func deflate(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	writer, err := flate.NewWriter(&buf, flate.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(data); err != nil {
		_ = writer.Close()
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
