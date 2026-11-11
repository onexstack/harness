// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset

// KeyProvider supplies the symmetric keys used by the container.
//
// Implementations must return a fresh copy on every call: the reader wipes the
// returned slice after use, and a cached backing array would be corrupted.
type KeyProvider interface {
	// ManifestKey returns the key that encrypts the manifest.
	ManifestKey() ([]byte, error)
	// Key returns the key for one bundle, e.g. "scaffold:project".
	Key(bundle string) ([]byte, error)
}
