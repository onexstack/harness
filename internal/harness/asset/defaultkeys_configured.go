// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build release

package asset

import (
	"errors"
	"os"
)

// configuredKeyProvider returns the key source selected by the environment:
// the remote key service when HARNESS_ASSET_KEY_ENDPOINT is set, otherwise the
// JSON key file named by HARNESS_ASSET_KEYS.
//
// ok is false when neither variable is set. A configured but unusable source is
// returned as an errProvider instead of falling through to another source: an
// operator who pointed at a key service or key file must not silently get
// different keys, because that would fail later with an opaque decryption
// error.
func configuredKeyProvider() (provider KeyProvider, ok bool) {
	if endpoint := os.Getenv("HARNESS_ASSET_KEY_ENDPOINT"); endpoint != "" {
		return remoteKeyProvider(endpoint), true
	}

	path := os.Getenv("HARNESS_ASSET_KEYS")
	if path == "" {
		return nil, false
	}
	provider, err := LoadKeyFile(path)
	if err != nil {
		return errProvider{err: err}, true
	}
	return provider, true
}

// remoteKeyProvider builds the client for the /v1/assets/keys service.
func remoteKeyProvider(endpoint string) KeyProvider {
	device, err := LoadOrCreateDeviceKey(os.Getenv("HARNESS_ASSET_DEVICE_KEY"))
	if err != nil {
		return errProvider{err: err}
	}
	provider, err := NewRemoteProvider(RemoteConfig{
		Endpoint:  endpoint,
		Device:    device,
		BuildID:   os.Getenv("HARNESS_ASSET_BUILD_ID"),
		BuildHash: os.Getenv("HARNESS_ASSET_BUILD_HASH"),
		// The production wiring passes a DPoP proof and token from the auth
		// stack. This bearer path exists for local testing against a
		// self-hosted key service.
		Authorization: func() (string, error) {
			token := os.Getenv("HARNESS_ASSET_TOKEN")
			if token == "" {
				return "", errors.New("asset: HARNESS_ASSET_TOKEN is not set")
			}
			return "Bearer " + token, nil
		},
	})
	if err != nil {
		return errProvider{err: err}
	}
	return provider
}
