// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build release && public

package asset

// DefaultKeyProvider resolves keys for the freely distributed CLI.
//
// A public artifact embeds the container that ships in this repository, and
// that container is encrypted with the deterministic development keys
// (scripts/harness-cos.sh runs `make generate` before building). Shipping the
// binary is therefore equivalent to shipping those keys: the container still
// keeps templates out of reach of `strings` and casual extraction, but it is
// not a secret. Falling back to the development provider makes a downloaded
// artifact work without any configuration.
//
// The environment still wins, so an operator can point a public build at the
// remote key service or a key file. Private distributions must be built
// without the `public` tag so they stay fail-closed.
func DefaultKeyProvider() KeyProvider {
	if provider, ok := configuredKeyProvider(); ok {
		return provider
	}
	return devProvider{}
}
