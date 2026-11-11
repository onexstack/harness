// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package assetdev derives deterministic keys for development builds and for
// the container generator.
//
// It is only imported by non-release builds and by the generator. A release
// binary does not link it, so these keys cannot decrypt a production
// container.
package assetdev

import (
	"crypto/hmac"
	"crypto/sha256"
)

var seed = []byte("harness asset development seed v1")

// ManifestKey returns the development manifest key.
func ManifestKey() []byte { return derive("manifest") }

// Key returns the development key for a bundle.
func Key(bundle string) []byte { return derive("bundle:" + bundle) }

func derive(label string) []byte {
	mac := hmac.New(sha256.New, seed)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}
