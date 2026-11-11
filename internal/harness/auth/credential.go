// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package auth turns the harness CLI into an authenticated client of the OneX
// platform.
//
// # The shape of the problem
//
// harness reaches OneX through the zlink gateway (`/onex/<service>/…`), and the
// gateway does no authentication of its own — every OneX service authenticates
// each request itself against a platform-issued JWT. So the CLI needs a token,
// and there is exactly one way to get one: AK/SK, created in the console under
// 「密钥管理」 (Key Management). `POST /v1/aksk/token` trades the pair for a ten-minute token
// bound to a client key this process holds, and every later request must carry
// a DPoP proof signed by it.
//
// A run with no key pair is anonymous, which is a legitimate state for the
// local-only commands and an error the moment one of them reaches the platform.
//
// # One interface, one place to attach it
//
// The token goes in an Authorization header, and it has the same lifecycle
// problems every credential does: obtain, cache, refresh before expiry, and
// re-obtain once after a 401. That is [Credential]. The second problem is that
// the CLI's HTTP calls are scattered across dozens of files and libraries,
// which is why the token is attached by a [http.RoundTripper] instead of at
// each call site. See transport.go for what that covers and what it does not.
package auth

import (
	"context"
	"errors"
	"time"
)

// Mode names how a credential was obtained.
//
// It exists so that output can say where a token came from without the caller
// re-deriving it, and so that behaviour that differs by mode — whether a proof
// must be attached, whether a logout is meaningful — has one field to read.
type Mode string

const (
	// ModeAnonymous carries no credential. The CLI's local-only commands use it,
	// and so does a run where the user configured no key pair.
	ModeAnonymous Mode = "anonymous"
	// ModeMachine is what the access-key exchange buys. It is DPoP-presented,
	// short-lived, and re-obtained by exchanging the AK/SK again.
	ModeMachine Mode = "machine"
)

// Token is one credential as the caller presents it.
type Token struct {
	// Access is the string that goes in the Authorization header.
	Access string
	// Scheme is the Authorization scheme: "DPoP" for a bound machine token
	// (RFC 9449 §7.1).
	Scheme string
	// ExpiresAt is when Access stops being accepted. It is derived from the
	// server's `expiresIn` — a duration rather than a timestamp, deliberately,
	// so a client whose clock is wrong still refreshes on schedule.
	ExpiresAt time.Time
	// RefreshAt is when this token should be replaced, set once at the moment it
	// was obtained from the lifetime the server reported.
	//
	// It is carried rather than recomputed because the recomputation is lossy:
	// once a token is read back from the cache all that is known is when it
	// dies, and "how much of its life is left" cannot be told from that without
	// also knowing the lifetime it started with — which differs by an order of
	// magnitude between the two credential kinds. Storing the decision's inputs
	// at the moment they are known makes the check one comparison.
	RefreshAt time.Time

	// UserID is the platform account the token belongs to (user-XXXXXX).
	UserID string
	// Name is a display label, when the issuer supplies one.
	Name string
	// AKSKID names the access key a machine token was bought with. Not a
	// secret — the console shows it — and it is what makes "which key is this
	// script using" answerable.
	AKSKID string
	// JKT is the RFC 7638 thumbprint of the client key a machine token is bound
	// to. It is the value the console's binding list shows, which is the only
	// way to tell one machine from another after the fact.
	JKT string
	// Mode records which path produced this token.
	Mode Mode
}

// Valid reports whether the token is worth presenting at all.
func (t Token) Valid() bool { return t.Access != "" }

// Credential is a source of tokens for one identity.
//
// # What an implementation owes its caller
//
// Token may be called from any goroutine, and more than one at a time; it must
// return a token with at least [RefreshMargin] of life left, obtaining or
// refreshing one if the cached value is older than that. Implementations are
// expected to collapse concurrent calls into a single round trip rather than
// minting several tokens for one moment — see the singleflight use in the
// providers.
//
// Invalidate discards the cached token so the next Token re-obtains it. It is
// called after a 401, which is the one signal that the cached value is no good
// for a reason this process cannot see: a sign-out watermark, a revoked key, a
// server that restarted its signing state.
type Credential interface {
	Mode() Mode
	Token(ctx context.Context) (Token, error)
	Invalidate()
	// Prover returns the key that must sign a proof for this credential's
	// tokens, or nil when the credential is bearer-presented. It is a method
	// rather than a type assertion so that "does this need a proof" is answered
	// in one place per mode.
	Prover() Prover
}

// Prover signs RFC 9449 proofs. [ClientKey] implements it.
type Prover interface {
	// Proof signs one request. htu is the path the *server* will see, and
	// accessToken is empty only for the request that obtains a credential.
	// See ClientKey.Proof.
	Proof(method, htu, accessToken string) (string, error)
	// Thumbprint is the RFC 7638 thumbprint of the signing key.
	Thumbprint() string
}

// RefreshMargin is how much of a token's life is spent before it is replaced.
//
// A fraction rather than an absolute duration, so the margin follows a change
// to the token lifetime the platform reports. Replacing at 20% of a ten-minute
// machine token leaves eight minutes — far more than any single request needs,
// and cheap, since re-exchanging is idempotent.
//
// The margin exists so that the ordinary path never sees a 401. It does not
// replace the 401 handler: a token can also be refused because it was
// invalidated elsewhere, which no margin can predict.
const RefreshMargin = 0.2

// refreshAt returns the moment a token obtained now with this lifetime should be
// replaced. A non-positive lifetime means the server did not report one; the
// token is then replaced as soon as it is used again, which is the safe reading
// of an answer this process could not understand.
func refreshAt(now time.Time, lifetime time.Duration) time.Time {
	if lifetime <= 0 {
		return now
	}
	return now.Add(lifetime).Add(-time.Duration(float64(lifetime) * RefreshMargin))
}

// usable reports whether a token can be presented without being replaced first.
func usable(t Token, now time.Time) bool {
	if !t.Valid() || t.ExpiresAt.IsZero() {
		return false
	}
	if now.After(t.ExpiresAt) {
		return false
	}
	// A RefreshAt that was never set — a row written before the column existed,
	// or a caller that built a Token by hand — falls back to the expiry itself,
	// which means "use it until it dies" rather than "never use it".
	if t.RefreshAt.IsZero() {
		return true
	}
	return now.Before(t.RefreshAt)
}

// The errors a caller is expected to branch on. Everything else a credential can
// fail with — a dead network, a 500 — is returned as it came, because the caller
// has nothing different to do about it.
var (
	// ErrLoginRequired means no usable credential is configured. It is the
	// "go and configure a key pair" answer, and it is deliberately actionable
	// rather than a bare "unauthorized".
	ErrLoginRequired = errors.New(
		"未登录：请在控制台「密钥管理」创建密钥，并写入 ~/.harness/harness.yaml 的 " +
			"user.access-key / user.secret-key（或设置 HARNESS_USER_ACCESS_KEY / HARNESS_USER_SECRET_KEY）")

	// ErrAKSKRejected means the server would not accept the access key. The
	// server does not say which half was wrong — an endpoint that distinguished
	// "no such key" from "wrong secret" would tell an attacker which access keys
	// exist — so neither can this.
	ErrAKSKRejected = errors.New("AK/SK 被拒绝：密钥不存在、已停用，或 secret-key 不正确")

	// ErrProofRejected means the DPoP proof did not verify. In a working client
	// this is nearly always a local clock outside the ±5 minute window, because
	// the proof is built by this process and its key is the one the token names.
	ErrProofRejected = errors.New("DPoP proof 被拒绝：请检查本机时钟是否准确")

	// ErrExchangeLimited means the exchange endpoint's attempt ceiling was hit.
	// It is counted before the credential is checked (the ceiling has to run
	// before the expensive work to bound anything), so this is "you are going too
	// fast", not "your key is wrong".
	ErrExchangeLimited = errors.New("换取令牌过于频繁，请稍后再试")

	// ErrMembershipRequired means the account behind the credential has no active
	// paid membership. Access keys are a member feature on OneX, and the gate is
	// checked on *use* as well as on creation — so a lapsed subscription stops a
	// running integration within one token lifetime. See the platform's
	// requirePaidMembership.
	ErrMembershipRequired = errors.New("该账号没有有效的会员（Pro / Max / Team），AK/SK 是会员能力")

	// ErrDeviceLimitReached means the account's tier already has as many devices
	// (access keys) as it allows. A device is an access key, and each key binds
	// at most one active client key, so this is "one more machine than the plan
	// covers" — not a broken credential.
	//
	// The remedy is deliberately named in the message: the console's 密钥管理 (Key Management) page
	// is the only place a key can be deleted, and "forbidden" without that
	// instruction leaves the reader looking at their secret.
	ErrDeviceLimitReached = errors.New(
		"当前会员档位的设备数已用尽：请在 OneX 控制台「账号 → 密钥管理」删除一把不再使用的密钥，或升级会员后再试")
)
