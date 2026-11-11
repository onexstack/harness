// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !release || public

package asset

import "code.feizaonet.com/ai/harness/internal/harness/assetdev"

// devProvider derives keys from the development seed. It is compiled only
// without -tags release.
type devProvider struct{}

func (devProvider) ManifestKey() ([]byte, error) { return assetdev.ManifestKey(), nil }

func (devProvider) Key(bundle string) ([]byte, error) { return assetdev.Key(bundle), nil }
