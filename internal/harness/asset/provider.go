// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset

// errProvider reports a configuration error from every key request. It is
// used when HARNESS_ASSET_KEYS is set but cannot be loaded, so the failure is
// visible instead of silently falling back to development keys.
type errProvider struct{ err error }

func (p errProvider) ManifestKey() ([]byte, error) { return nil, p.err }

func (p errProvider) Key(string) ([]byte, error) { return nil, p.err }
