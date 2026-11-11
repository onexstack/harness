// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build release && !public

package asset

import "errors"

// DefaultKeyProvider reads keys from the remote key service or
// HARNESS_ASSET_KEYS. A private release binary has no development keys
// compiled in, so an unconfigured or invalid key source fails closed.
//
// The freely distributed CLI is built with the `public` tag instead; see
// defaultkeys_public.go.
func DefaultKeyProvider() KeyProvider {
	if provider, ok := configuredKeyProvider(); ok {
		return provider
	}
	return errProvider{err: errors.New(
		"asset: key service not configured (set HARNESS_ASSET_KEY_ENDPOINT or HARNESS_ASSET_KEYS)",
	)}
}
