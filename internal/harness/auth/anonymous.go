// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import "context"

// anonymousCredential carries nothing.
//
// # Why this is a Credential rather than an error case
//
// Most of what the CLI does is local: `create` renders templates, `convention`
// prints house rules, `standard` validates names. Those commands must run on a
// machine that has never configured an access key, and "there is no credential"
// has to be an ordinary state rather than a failure — so it is a value, and only
// a command that actually reaches OneX turns it into an error.
type anonymousCredential struct{}

// NewAnonymous returns a credential that presents nothing.
func NewAnonymous() Credential { return anonymousCredential{} }

func (anonymousCredential) Mode() Mode { return ModeAnonymous }

func (anonymousCredential) Prover() Prover { return nil }

func (anonymousCredential) Invalidate() {}

// Token returns an empty token and no error.
//
// The transport reads the emptiness and attaches no Authorization header, which
// is what lets a local-only command work while a command that needs a token gets
// the local "not configured" error before it is sent.
func (anonymousCredential) Token(context.Context) (Token, error) {
	return Token{Mode: ModeAnonymous}, nil
}
