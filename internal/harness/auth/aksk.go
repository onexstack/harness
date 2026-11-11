// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// TokenStore is the piece of the local store a credential needs, as an
// interface so a test can supply a map.
//
// *store.Store satisfies it.
type TokenStore interface {
	GetToken(server string) (*store.Token, error)
	PutToken(t *store.Token) error
	DeleteToken(server string) error
}

// ExchangePath is the operation that trades an AK/SK pair for a machine token.
//
// It is iam's, and it is the only route on the platform reached with no bearer
// token: the credential is in the body and the proof of possession is the DPoP
// header. See onex-rfcs 22-AKSK鉴权与发送方约束 (AK/SK authentication and sender constraints).
const ExchangePath = "/v1/aksk/token"

// AKSKOptions configures the machine credential.
type AKSKOptions struct {
	// Gateway addresses the platform. Required.
	Gateway *Gateway
	// AccessKey and SecretKey are the pair from the console's 「密钥管理」 (Key Management).
	// Required.
	AccessKey string
	SecretKey string
	// Label names this client in the owner's binding list — "build-box", "ci",
	// "colin-mbp". Optional on the wire, and worth setting: it is the only thing
	// that makes "which machine is this" answerable after the fact.
	Label string
	// Key is the client key the token will be bound to. Required, and created by
	// the caller so that a run which never reaches this code path does not
	// create a key file.
	Key *ClientKey
	// Store caches the token across invocations. Optional; without it every
	// process exchanges once, which is correct but spends the endpoint's attempt
	// ceiling for no reason.
	Store TokenStore
	// Now is the clock. Optional; the tests set it.
	Now func() time.Time
}

// akskCredential exchanges an access key for a short-lived, sender-constrained
// token, and re-exchanges when that token is nearly spent.
//
// # Why re-exchanging is not a cost
//
// The token lives ten minutes. Re-exchanging is an indexed SELECT, a constant-time
// digest comparison, one row update and one signature — and the row update is
// idempotent for the same client key, so a client that exchanges every eight
// minutes never disturbs its own binding. What it does spend is the exchange
// endpoint's attempt ceiling (60 per access key per 15 minutes), which is why the
// token is also cached on disk: with `harness mcp` running every tool call as a
// fresh subprocess, "exchange once per process" would reach that ceiling in a
// busy agent run.
type akskCredential struct {
	opts  AKSKOptions
	realm string

	mu      sync.Mutex
	current Token
	loaded  bool
	sf      singleflight.Group
}

// NewAKSK returns a credential backed by an access key pair.
func NewAKSK(opts AKSKOptions) (Credential, error) {
	if opts.Gateway == nil {
		return nil, errors.New("AK/SK 凭据需要一个网关地址")
	}
	if opts.AccessKey == "" || opts.SecretKey == "" {
		return nil, errors.New("AK/SK 凭据需要同时提供 access-key 与 secret-key")
	}
	if opts.Key == nil {
		return nil, errors.New("AK/SK 凭据需要一个客户端密钥（用于 DPoP 绑定）")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}

	return &akskCredential{
		opts:  opts,
		realm: MachineRealm(opts.Gateway),
	}, nil
}

// MachineRealm is the cache key a machine token is stored under.
//
// The suffix keeps it apart from a chat server's own token row, which is keyed
// by the server URL: one gateway hosts one machine credential, and only one row
// can carry the bare URL.
//
// The key is the full mount address, not the origin: two deployments on one host
// — production on /onex and the test environment on /test/onex — mint different
// tokens, and a cache that shared them would hand one environment's token to the
// other. See [Gateway.Address] for why the default mount is still spelled without
// its prefix.
func MachineRealm(g *Gateway) string {
	if g == nil {
		return "#machine"
	}
	return g.Address() + "#machine"
}

func (c *akskCredential) Mode() Mode { return ModeMachine }

// Prover returns the client key, which is what makes this a DPoP credential
// rather than a bearer one.
func (c *akskCredential) Prover() Prover { return c.opts.Key }

// Invalidate drops the cached token so the next call exchanges again.
func (c *akskCredential) Invalidate() {
	c.mu.Lock()
	c.current = Token{}
	c.mu.Unlock()
	// Forget the in-flight call as well, or a caller that arrives while an
	// exchange is running would be handed the very result this method was called
	// to discard.
	c.sf.Forget(c.realm)
}

// Token returns a machine token with at least the refresh margin left.
func (c *akskCredential) Token(ctx context.Context) (Token, error) {
	now := c.opts.Now()

	c.mu.Lock()
	if t := c.current; usable(t, now) {
		c.mu.Unlock()
		return t, nil
	}
	c.mu.Unlock()

	// One exchange per moment, however many goroutines ask. The shared context
	// is the first caller's, which is the standard trade: a caller that cancels
	// cancels the others' exchange too, and the alternative — minting several
	// tokens for one instant — spends the attempt ceiling to produce credentials
	// that overwrite each other.
	v, err, _ := c.sf.Do(c.realm, func() (any, error) {
		return c.obtain(ctx, now)
	})
	if err != nil {
		return Token{}, err
	}
	return v.(Token), nil
}

// obtain loads a cached token if it has not looked yet, and exchanges otherwise.
func (c *akskCredential) obtain(ctx context.Context, now time.Time) (Token, error) {
	c.mu.Lock()
	if t := c.current; usable(t, now) {
		c.mu.Unlock()
		return t, nil
	}
	firstLook := !c.loaded
	c.loaded = true
	c.mu.Unlock()

	if firstLook {
		if t, ok := c.loadFromStore(now); ok {
			c.mu.Lock()
			c.current = t
			c.mu.Unlock()
			return t, nil
		}
	}

	token, err := c.exchange(ctx, now)
	if err != nil {
		return Token{}, err
	}

	c.mu.Lock()
	c.current = token
	c.mu.Unlock()

	// A cache write that fails is not a failed login: the token in hand works,
	// and the only cost of losing it is one more exchange later. Reporting it
	// would turn a read-only directory into an authentication failure.
	if c.opts.Store != nil {
		_ = c.opts.Store.PutToken(&store.Token{
			Server:    c.realm,
			Token:     token.Access,
			UserID:    token.UserID,
			Name:      token.Name,
			ExpiresAt: token.ExpiresAt.Unix(),
			RefreshAt: token.RefreshAt.Unix(),
			Scheme:    token.Scheme,
			AKSKID:    token.AKSKID,
			JKT:       token.JKT,
		})
	}
	return token, nil
}

// loadFromStore returns a cached machine token that is still worth using.
func (c *akskCredential) loadFromStore(now time.Time) (Token, bool) {
	if c.opts.Store == nil {
		return Token{}, false
	}
	stored, err := c.opts.Store.GetToken(c.realm)
	if err != nil || stored == nil || stored.Token == "" {
		return Token{}, false
	}

	// Every row this credential reads is a machine token, and machine tokens are
	// DPoP-presented. A row without the column predates it, when the machine
	// path was the only one writing here; DPoP is therefore the reading that
	// matches what that row actually held.
	scheme := stored.Scheme
	if scheme == "" {
		scheme = "DPoP"
	}

	t := Token{
		Access:    stored.Token,
		Scheme:    scheme,
		ExpiresAt: time.Unix(stored.ExpiresAt, 0),
		UserID:    stored.UserID,
		Name:      stored.Name,
		AKSKID:    stored.AKSKID,
		JKT:       stored.JKT,
		Mode:      ModeMachine,
	}
	if stored.RefreshAt != 0 {
		t.RefreshAt = time.Unix(stored.RefreshAt, 0)
	}
	if !usable(t, now) {
		return Token{}, false
	}
	return t, true
}

// exchangeRequest is the body of the exchange.
//
// The field names are the contract's, checked against iam.proto rather than
// inferred: `accessKey`, `secretKey`, `label`.
type exchangeRequest struct {
	AccessKey string `json:"accessKey"`
	SecretKey string `json:"secretKey"`
	Label     string `json:"label,omitempty"`
}

// exchangeResponse is what an exchange buys.
//
// AKSKID is spelled in capitals because that is the proto field's name and the
// wire key follows it; `expiresIn` is a number of seconds rather than a
// timestamp, which is why ExpiresAt is computed here instead of parsed.
type exchangeResponse struct {
	AccessToken string `json:"accessToken"`
	TokenType   string `json:"tokenType"`
	ExpiresIn   int64  `json:"expiresIn"`
	AKSKID      string `json:"AKSKID"`
}

// exchange performs one token exchange.
//
// # The order of the work, and why the proof is built first
//
// The proof covers the method and the path, and nothing about the body, so it
// could be built after serialising the request. It is built before so that a
// failure to build one is reported without having sent a request that carries an
// AK/SK — a credential that should leave this process as rarely as possible.
func (c *akskCredential) exchange(ctx context.Context, now time.Time) (Token, error) {
	body, err := json.Marshal(exchangeRequest{
		AccessKey: c.opts.AccessKey,
		SecretKey: c.opts.SecretKey,
		Label:     c.opts.Label,
	})
	if err != nil {
		return Token{}, fmt.Errorf("encode exchange request: %w", err)
	}

	// The proof's `htu` is the path iam sees, which is the upstream path — the
	// gateway strips `/onex/iam` before forwarding. See ClientKey.Proof.
	proof, err := c.opts.Key.Proof(http.MethodPost, ExchangePath, "")
	if err != nil {
		return Token{}, fmt.Errorf("build DPoP proof: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.opts.Gateway.URL(ServiceIAM, ExchangePath), bytes.NewReader(body))
	if err != nil {
		return Token{}, fmt.Errorf("build exchange request: %w", err)
	}
	req.Header.Set("DPoP", proof)

	var resp exchangeResponse
	if err := c.opts.Gateway.Do(req, &resp); err != nil {
		return Token{}, translateExchangeError(err)
	}
	if resp.AccessToken == "" {
		return Token{}, fmt.Errorf("换票成功但响应里没有令牌：%+v", resp)
	}

	// tokenType is the scheme iam wants the token presented with — "DPoP" per
	// RFC 9449 §7.1. It is read from the response rather than assumed so that a
	// server-side change of scheme is followed instead of contradicted.
	scheme := resp.TokenType
	if scheme == "" {
		scheme = "DPoP"
	}

	ttl := time.Duration(resp.ExpiresIn) * time.Second
	if ttl <= 0 {
		// The contract always sends one. A zero would make the token look
		// permanently stale and exchange on every request, which is the ceiling
		// this cache exists to stay under — so it falls back to the documented
		// lifetime rather than to zero.
		ttl = 10 * time.Minute
	}

	return Token{
		Access:    resp.AccessToken,
		Scheme:    scheme,
		ExpiresAt: now.Add(ttl),
		RefreshAt: refreshAt(now, ttl),
		AKSKID:    resp.AKSKID,
		JKT:       c.opts.Key.Thumbprint(),
		Mode:      ModeMachine,
	}, nil
}

// translateExchangeError turns the platform's error codes into the ones a caller
// branches on.
//
// Everything unrecognised is returned as it came: the exchange has exactly five
// answers worth acting on, and inventing a sixth would hide the message that
// says what actually went wrong.
//
// The endpoint's path used to be appended to each sentence. It was dropped
// because all five answers come from the same route by construction — it named
// nothing the reader did not already know — and because it was the prefixed
// gateway path, which is deployment detail in a message meant for a user.
func translateExchangeError(err error) error {
	var api *APIError
	if !errors.As(err, &api) {
		return err
	}
	switch api.Code {
	case CodeAKSKCredentialInvalid:
		return ErrAKSKRejected
	case CodeAKSKProofInvalid:
		return ErrProofRejected
	case CodeAKSKExchangeRateLimited:
		return ErrExchangeLimited
	case CodeMembershipRequired:
		return ErrMembershipRequired
	case CodeAKSKDeviceLimitReached:
		return ErrDeviceLimitReached
	default:
		return err
	}
}

// DefaultLabel names this client in an owner's binding list.
//
// # Why the thumbprint is part of it
//
// The list is per access key, and a hostname is neither unique nor stable: two
// laptops can both be "MacBook-Pro", and renaming one changes it. The value that
// actually identifies a binding is the client key's RFC 7638 thumbprint, which
// the platform stores alongside the key. Its short prefix makes the label
// unique without turning a display field into a fingerprint dump.
//
// Hostname and suffix are both omitted when unavailable: a label is optional on
// the wire, and refusing to exchange over a cosmetic field would be a poor
// trade.
func DefaultLabel(key *ClientKey) string {
	suffix := ""
	if key != nil {
		if t := key.Thumbprint(); len(t) >= 8 {
			suffix = "-" + t[:8]
		}
	}

	host, err := os.Hostname()
	if err != nil || host == "" {
		return "harness" + suffix
	}
	return "harness@" + host + suffix
}
