// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !release

package asset

import "os"

// DefaultKeyProvider returns the development provider, or the key file named
// by HARNESS_ASSET_KEYS when it is set. The latter lets a local release build
// run against a production container without embedding keys.
func DefaultKeyProvider() KeyProvider {
	if path := os.Getenv("HARNESS_ASSET_KEYS"); path != "" {
		provider, err := LoadKeyFile(path)
		if err != nil {
			return errProvider{err: err}
		}
		return provider
	}
	return devProvider{}
}
