// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package asset implements the encrypted container that replaces the statik
// template archive.
//
// The container is a header, an encrypted JSON manifest, and a sequence of
// individually encrypted payloads. The manifest holds paths, bundle names,
// offsets, nonces and plaintext hashes; it is encrypted so the directory
// structure is not readable from the binary. Payloads are deflated before
// AES-256-GCM encryption.
package asset

import (
	"encoding/binary"
	"fmt"
	"strconv"
)

const (
	// Magic identifies the container. It is deliberately short; it is not a
	// secret.
	Magic = "ONXASST1"
	// FormatVersion is bumped when the layout changes.
	FormatVersion uint16 = 1
	// HeaderSize is the fixed header length.
	HeaderSize = 64
)

// Header is the fixed-size container header.
type Header struct {
	Version       uint16
	Flags         uint16
	BuildNonce    [16]byte
	KeyID         [16]byte
	ManifestLen   uint32
	ManifestNonce [12]byte
}

// Manifest is the decrypted table of contents.
type Manifest struct {
	Version int             `json:"version"`
	Entries []ManifestEntry `json:"entries"`
}

// ManifestEntry describes one embedded file.
type ManifestEntry struct {
	Path   string `json:"path"`   // leading slash, e.g. "/project/go.mod"
	Bundle string `json:"bundle"` // key bundle, e.g. "scaffold:project"
	Mode   uint32 `json:"mode"`   // permission bits only
	Size   int64  `json:"size"`   // plaintext size
	Offset int64  `json:"offset"` // ciphertext offset from payload start
	Cipher int64  `json:"cipher"` // ciphertext length
	Nonce  string `json:"nonce"`  // base64, 12 bytes
	SHA256 string `json:"sha256"` // hex of the plaintext
}

// Marshal encodes the header.
func (h Header) Marshal() []byte {
	buf := make([]byte, HeaderSize)
	copy(buf[0:8], Magic)
	binary.BigEndian.PutUint16(buf[8:10], h.Version)
	binary.BigEndian.PutUint16(buf[10:12], h.Flags)
	copy(buf[12:28], h.BuildNonce[:])
	copy(buf[28:44], h.KeyID[:])
	binary.BigEndian.PutUint32(buf[44:48], h.ManifestLen)
	copy(buf[48:60], h.ManifestNonce[:])
	// bytes 60:64 reserved
	return buf
}

// ParseHeader decodes and validates a container header.
func ParseHeader(data []byte) (Header, error) {
	var h Header
	if len(data) < HeaderSize {
		return h, fmt.Errorf("asset: container is %d bytes, need at least %d", len(data), HeaderSize)
	}
	if string(data[0:8]) != Magic {
		return h, fmt.Errorf("asset: bad magic %q", data[0:8])
	}
	h.Version = binary.BigEndian.Uint16(data[8:10])
	if h.Version != FormatVersion {
		return h, fmt.Errorf("asset: unsupported format version %d", h.Version)
	}
	h.Flags = binary.BigEndian.Uint16(data[10:12])
	copy(h.BuildNonce[:], data[12:28])
	copy(h.KeyID[:], data[28:44])
	h.ManifestLen = binary.BigEndian.Uint32(data[44:48])
	copy(h.ManifestNonce[:], data[48:60])
	if int(h.ManifestLen) > len(data)-HeaderSize {
		return h, fmt.Errorf("asset: manifest length %d exceeds container", h.ManifestLen)
	}
	return h, nil
}

// ManifestAAD binds the manifest ciphertext to the format version and build.
func ManifestAAD(buildNonce [16]byte) []byte {
	out := make([]byte, 0, len("manifest")+1+4+1+len(buildNonce))
	out = append(out, "manifest"...)
	out = append(out, 0)
	out = strconv.AppendUint(out, uint64(FormatVersion), 10)
	out = append(out, 0)
	out = append(out, buildNonce[:]...)
	return out
}

// AssetAAD binds an asset ciphertext to its path, bundle, plaintext hash and
// build. Swapping payloads or mixing builds fails authentication.
func AssetAAD(path, bundle, sha256Hex string, buildNonce [16]byte) []byte {
	return []byte(path + "\x00" + bundle + "\x00" + sha256Hex + "\x00" + string(buildNonce[:]))
}
