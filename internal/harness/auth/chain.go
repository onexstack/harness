// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"fmt"
	"strings"
)

// ResolveOptions is everything needed to pick a credential, as plain values.
//
// They are plain strings rather than the CLI's option struct so that this
// package does not depend on how the CLI reads its configuration — which is the
// thing that changes when a flag is renamed, and the thing this must not care
// about.
type ResolveOptions struct {
	// Gateway addresses the platform. Required when a key pair is configured:
	// a credential that cannot be used is worse than an obvious "not configured".
	Gateway *Gateway

	// AccessKey and SecretKey are the console's key pair, the only credentials
	// OneX accepts from this CLI.
	AccessKey string
	SecretKey string
	// Label names this client in the owner's binding list. Optional.
	Label string

	// Store caches tokens across invocations. Optional.
	Store TokenStore
	// ClientKeyPath overrides where the DPoP client key lives. Optional; it
	// defaults to ~/.harness/onex-client-key.pem.
	ClientKeyPath string
}

// Resolve picks the credential the configuration describes.
//
// # The only two outcomes
//
//  1. a complete AK/SK pair — a machine identity that needs no interaction;
//  2. nothing at all, for the commands that are local-only.
//
// # Why nothing falls back
//
// A half-supplied pair is an error, never a quiet downgrade to anonymous: the
// common shape of a mistyped environment variable must fail where it is
// visible, rather than becoming a 401 from a correctly-configured deployment.
//
// # Why a missing gateway is only an error when something needs it
//
// The local-only commands are the majority of the CLI, and they must work on a
// machine that has never heard of OneX. So "no key pair" resolves to the
// anonymous credential; only the machine credential requires a gateway, and it
// says so itself.
func Resolve(opts ResolveOptions) (Credential, error) {
	accessKey := strings.TrimSpace(opts.AccessKey)
	secretKey := strings.TrimSpace(opts.SecretKey)
	if (accessKey != "") != (secretKey != "") {
		// Name the half that was supplied, so the message says which one is
		// missing rather than only that one is.
		half := "secret-key，缺 access-key"
		if accessKey != "" {
			half = "access-key，缺 secret-key"
		}
		return nil, fmt.Errorf("access-key 与 secret-key 必须成对提供（只设置了 %s）", half)
	}
	if accessKey == "" {
		return NewAnonymous(), nil
	}

	if opts.Gateway == nil {
		return nil, fmt.Errorf("配置了 AK/SK 但没有网关地址：请设置 HARNESS_GATEWAY_ADDRESS 或 --gateway.address")
	}

	// The client key is loaded or created only on this branch. A run that never
	// uses AK/SK must not leave a private key on disk, and a run that does use
	// one must have it before the first exchange.
	key, err := LoadOrCreateClientKey(opts.ClientKeyPath)
	if err != nil {
		return nil, err
	}
	label := opts.Label
	if label == "" {
		label = DefaultLabel(key)
	}
	return NewAKSK(AKSKOptions{
		Gateway:   opts.Gateway,
		AccessKey: accessKey,
		SecretKey: secretKey,
		Label:     label,
		Key:       key,
		Store:     opts.Store,
	})
}
