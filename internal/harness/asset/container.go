// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"sync"

	"code.feizaonet.com/ai/harness/internal/harness/securemem"
)

// FS is the read-only filesystem backed by an encrypted container.
//
// The manifest is decrypted lazily, on the first filesystem operation, so
// importing the package (and starting a command that does not touch templates)
// performs no key request and no decryption.
type FS struct {
	data         []byte
	header       Header
	provider     KeyProvider
	payloadStart int

	once     sync.Once
	manifest *Manifest
	err      error
	files    map[string]*ManifestEntry
	dirs     map[string][]fs.DirEntry
}

// New parses the container header and returns a lazy filesystem. It does not
// decrypt anything or contact the key provider.
func New(data []byte, provider KeyProvider) (*FS, error) {
	header, err := ParseHeader(data)
	if err != nil {
		return nil, err
	}
	if provider == nil {
		return nil, fmt.Errorf("asset: nil key provider")
	}
	payloadStart := HeaderSize + int(header.ManifestLen)
	if payloadStart > len(data) {
		return nil, fmt.Errorf("asset: manifest ends at %d, container is %d bytes", payloadStart, len(data))
	}
	return &FS{
		data:         data,
		header:       header,
		provider:     provider,
		payloadStart: payloadStart,
	}, nil
}

func (f *FS) ensure() error {
	f.once.Do(func() { f.err = f.loadManifest() })
	return f.err
}

func (f *FS) loadManifest() error {
	key, err := f.provider.ManifestKey()
	if err != nil {
		return fmt.Errorf("asset: manifest key: %w", err)
	}
	defer securemem.Zero(key)

	plaintext, err := openGCM(key, f.header.ManifestNonce[:], f.data[HeaderSize:f.payloadStart], ManifestAAD(f.header.BuildNonce))
	if err != nil {
		return fmt.Errorf("asset: decrypt manifest: %w", err)
	}
	defer securemem.Zero(plaintext)

	var manifest Manifest
	if err := json.Unmarshal(plaintext, &manifest); err != nil {
		return fmt.Errorf("asset: parse manifest: %w", err)
	}
	if manifest.Version != int(FormatVersion) {
		return fmt.Errorf("asset: manifest version %d, want %d", manifest.Version, FormatVersion)
	}
	f.manifest = &manifest
	f.buildTree()
	return nil
}

func (f *FS) buildTree() {
	f.files = make(map[string]*ManifestEntry, len(f.manifest.Entries))
	f.dirs = make(map[string][]fs.DirEntry)

	dirSet := map[string]struct{}{"/": {}}
	for i := range f.manifest.Entries {
		entry := &f.manifest.Entries[i]
		entry.Path = CleanPath(entry.Path)
		f.files[entry.Path] = entry

		for dir := path.Dir(entry.Path); ; dir = path.Dir(dir) {
			dirSet[dir] = struct{}{}
			if dir == "/" {
				break
			}
		}
	}

	for i := range f.manifest.Entries {
		entry := &f.manifest.Entries[i]
		parent := path.Dir(entry.Path)
		f.dirs[parent] = append(f.dirs[parent], &dirEntry{info: fileInfo{
			name: path.Base(entry.Path),
			size: entry.Size,
			mode: fs.FileMode(entry.Mode),
		}})
	}
	for dir := range dirSet {
		if dir == "/" {
			continue
		}
		parent := path.Dir(dir)
		f.dirs[parent] = append(f.dirs[parent], &dirEntry{info: fileInfo{
			name: path.Base(dir),
			dir:  true,
		}})
	}
	for dir := range f.dirs {
		entries := f.dirs[dir]
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	}
}

func (f *FS) readFile(name string) ([]byte, error) {
	if err := f.ensure(); err != nil {
		return nil, err
	}
	entry, ok := f.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}

	key, err := f.provider.Key(entry.Bundle)
	if err != nil {
		return nil, fmt.Errorf("asset: key for %s: %w", name, err)
	}
	defer securemem.Zero(key)

	nonce, err := base64.StdEncoding.DecodeString(entry.Nonce)
	if err != nil {
		return nil, fmt.Errorf("asset: nonce for %s: %w", name, err)
	}
	if entry.Offset < 0 || entry.Cipher < 0 {
		return nil, fmt.Errorf("asset: invalid range for %s", name)
	}
	start := f.payloadStart + int(entry.Offset)
	end := start + int(entry.Cipher)
	if start < f.payloadStart || end > len(f.data) {
		return nil, fmt.Errorf("asset: range for %s is outside the container", name)
	}

	compressed, err := openGCM(key, nonce, f.data[start:end], AssetAAD(name, entry.Bundle, entry.SHA256, f.header.BuildNonce))
	if err != nil {
		return nil, fmt.Errorf("asset: decrypt %s: %w", name, err)
	}
	defer securemem.Zero(compressed)

	plaintext, err := inflate(compressed)
	if err != nil {
		return nil, fmt.Errorf("asset: inflate %s: %w", name, err)
	}
	if int64(len(plaintext)) != entry.Size {
		securemem.Zero(plaintext)
		return nil, fmt.Errorf("asset: %s is %d bytes, manifest says %d", name, len(plaintext), entry.Size)
	}
	sum := sha256.Sum256(plaintext)
	if hex.EncodeToString(sum[:]) != entry.SHA256 {
		securemem.Zero(plaintext)
		return nil, fmt.Errorf("asset: %s failed the plaintext hash check", name)
	}
	return plaintext, nil
}

func openGCM(key, nonce, ciphertext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ciphertext, aad)
}

func inflate(data []byte) ([]byte, error) {
	reader := flate.NewReader(bytes.NewReader(data))
	defer reader.Close()
	return io.ReadAll(reader)
}
