// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// drainLimit bounds what is read back from a response being discarded.
//
// net/http reads up to 2KB itself when closing a response it wants to reuse, and
// a body longer than that is not worth reading to keep one connection: the point
// is to avoid a handshake, not to be exact.
const drainLimit = 2 << 10

// Transport attaches a credential to every request addressed to the OneX
// gateway, and to nothing else.
//
// # Why a RoundTripper, and not the call sites
//
// The CLI's HTTP calls are scattered: dozens of `http.Client` values built at
// integration points that have nothing to do with authentication — a RAG
// backend, a Feishu app, an upgrade check. Adding a credential to each would be
// dozens of edits, each of which could be forgotten, and the next integration
// would be the one that forgot. `http.Client.Do` reads `http.DefaultTransport`
// when its own Transport is nil, so replacing that value once authenticates
// every client built from it without touching any of them.
//
// # Why it must be scoped, and what the scope is
//
// Those same dozens of clients point at third parties. A transport that attached
// an Authorization header indiscriminately would send the platform's credential
// to GitHub, Pinecone and the company's Feishu tenant — a leak that no test of
// this package's own behaviour would notice, because every request it made would
// look correct.
//
// The scope is therefore two conditions, and both must hold: the request's
// origin is the configured gateway, and its path is under the mount prefix. A
// misconfiguration then fails as "the OneX call had no credential" — a 401 on
// one path — rather than as a credential in the wrong place.
//
// # What it does not cover, stated plainly
//
//   - **WebSocket handshakes.** `websocket.DefaultDialer` builds its own request
//     and never consults an http.Client's transport. The one such call in this
//     repository (`internal/harness/chat`) addresses oai-chat-apiserver rather
//     than OneX, so it is out of scope here — but a future OneX WebSocket client
//     must attach the credential by hand.
//   - **Clients that set their own Transport.** A `resty.New()` that installs a
//     custom transport, or an `&http.Client{Transport: …}`, bypasses this. None
//     of them address OneX today; one that starts to will fail with a 401 rather
//     than leak, which is the failure direction this design chooses.
//   - **Redirects to another host.** Left to net/http, which strips
//     Authorization across origins.
type Transport struct {
	// Next is the transport that actually performs the request.
	Next http.RoundTripper

	// Origin is the gateway's origin, scheme and host, with no trailing slash —
	// for example `http://42.193.227.205:8889`.
	Origin string
	// Prefix is the mount path, normally `/onex`.
	Prefix string

	// Cred supplies the token. Required.
	Cred Credential
}

// NewTransport wraps next so that onex requests carry cred.
//
// A nil next means "the plain transport", not "whatever http.DefaultTransport
// currently is". The distinction matters because this package installs itself as
// the default — building a second one on top of the first would attach the
// credential twice and sign two proofs for one request, which is the kind of
// mistake that works until a replay guard notices the second jti.
func NewTransport(next http.RoundTripper, gateway *Gateway, cred Credential) (*Transport, error) {
	if next == nil {
		next = plainTransport()
	}
	if gateway == nil {
		return nil, fmt.Errorf("凭证传输层需要一个网关地址")
	}
	if cred == nil {
		return nil, fmt.Errorf("凭证传输层需要一个凭据来源")
	}

	origin, err := originOf(gateway.Base)
	if err != nil {
		return nil, err
	}
	return &Transport{Next: next, Origin: origin, Prefix: gateway.Prefix, Cred: cred}, nil
}

// InstallAuthenticated replaces http.DefaultTransport so that every client built
// from it authenticates against OneX.
//
// It returns a function that puts the previous transport back, which is what a
// test needs and what a long-lived process would need if it ever wanted to stop.
// The CLI calls it once, early, and never restores it.
//
// # Why replacing a package-level variable is acceptable here
//
// It is the one mutation of global state this package performs, and it is
// deliberate: the alternative is editing every call site, which is the thing
// that rots. The scope check above is what keeps the blast radius to the gateway.
func InstallAuthenticated(gateway *Gateway, cred Credential) (restore func(), err error) {
	previous := http.DefaultTransport

	// Installing twice is a no-op rather than a second layer. Every request
	// would otherwise carry two Authorization headers and two proofs, which the
	// platform refuses as a malformed request — a failure that would point at
	// the caller rather than at the second install.
	if _, already := previous.(*Transport); already {
		return func() {}, nil
	}

	transport, err := NewTransport(previous, gateway, cred)
	if err != nil {
		return nil, err
	}
	http.DefaultTransport = transport
	return func() { http.DefaultTransport = previous }, nil
}

// NewClient returns a client that authenticates against OneX, for callers that
// would rather not rely on the package-level default.
//
// A nil or anonymous credential yields a plain client: there is nothing to
// attach, and a client that refused to be built would make the local-only
// commands carry an error path they do not need.
func NewClient(gateway *Gateway, cred Credential, timeout time.Duration) (*http.Client, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if gateway == nil || cred == nil || cred.Mode() == ModeAnonymous {
		return &http.Client{Timeout: timeout}, nil
	}

	transport, err := NewTransport(nil, gateway, cred)
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}

// NewStreamClient returns a client that authenticates and imposes no overall
// deadline.
//
// # Why this is a second constructor rather than a timeout argument
//
// http.Client.Timeout covers the whole exchange, body included — so a client
// built for request/response cannot carry a stream, and one built for a stream
// cannot bound a request. The distinction is worth a name: a stream's bound is
// the context its caller already holds, and cancelling that context is how a
// stream ends.
//
// The transport is built the same way the bounded client's is, so the scoping —
// gateway origin, mount prefix, one fresh proof per request — has one
// implementation.
func NewStreamClient(gateway *Gateway, cred Credential) (*http.Client, error) {
	if gateway == nil || cred == nil || cred.Mode() == ModeAnonymous {
		return &http.Client{}, nil
	}

	transport, err := NewTransport(nil, gateway, cred)
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: transport}, nil
}

// RoundTrip implements http.RoundTripper.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !t.matches(req.URL) {
		return t.Next.RoundTrip(req)
	}

	resp, err := t.attempt(req)
	if err != nil {
		return nil, err
	}

	// One retry, and only for a credential that can be replaced. A 401 on a
	// token this process obtained itself means the cached value is no good for a
	// reason it cannot see — a key disabled in the console, a rebind that
	// revoked it, a server that restarted its signing state — and re-obtaining
	// once is the answer.
	//
	// An anonymous credential is not retried: there is nothing to replace, and
	// a retry would be the same credential-less request twice.
	//
	// The body is the constraint: a request that *has* one and cannot replay it
	// (no GetBody, which net/http sets for the readers it recognises) is
	// returned as-is rather than retried with an empty body — a retry that
	// silently dropped a payload would be far worse than the 401 it replaced.
	//
	// A request with no body is always replayable, and that is the common case:
	// every GET the CLI makes, and the one that discovers an expired token.
	if resp.StatusCode != http.StatusUnauthorized || !replaceable(t.Cred) {
		return resp, nil
	}
	if req.Body != nil && req.GetBody == nil {
		return resp, nil
	}
	if resp.Body != nil {
		// Drained before closing, so the connection goes back to the pool rather
		// than being torn down. net/http reuses a connection only if the body
		// was read to the end; a retry path that discards it silently costs a new
		// TCP and TLS handshake on the request that follows.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, drainLimit))
		_ = resp.Body.Close()
	}

	t.Cred.Invalidate()

	retry := req.Clone(req.Context())
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, fmt.Errorf("重放请求体失败: %w", err)
		}
		retry.Body = body
	}

	return t.attempt(retry)
}

// attempt performs one request with a freshly obtained credential.
func (t *Transport) attempt(req *http.Request) (*http.Response, error) {
	token, err := t.Cred.Token(req.Context())
	if err != nil {
		return nil, err
	}

	out := req.Clone(req.Context())

	// An anonymous credential has nothing to present, and the request goes out
	// unmodified. The platform's own 401 is a better answer than one invented
	// here, because it names the endpoint that wanted a token.
	if !token.Valid() {
		return t.Next.RoundTrip(out)
	}

	scheme := token.Scheme
	if scheme == "" {
		scheme = "Bearer"
	}

	// The proof is built per request and never cached: RFC 9449 requires a unique
	// `jti`, and the platform's verifier refuses a second use of one within the
	// freshness window. `htu` is the path the service sees, which is why the
	// gateway prefix comes off here rather than being signed as written.
	if prover := t.Cred.Prover(); prover != nil {
		upstream, ok := UpstreamPath(t.Prefix, out.URL.Path)
		if !ok {
			// Matching said this is one of ours, so this cannot happen; refusing
			// rather than signing a proof over the wrong path keeps the two
			// checks from disagreeing silently.
			return nil, fmt.Errorf("无法从 %s 推导上游路径", out.URL.Path)
		}
		proof, err := prover.Proof(out.Method, upstream, token.Access)
		if err != nil {
			return nil, err
		}
		out.Header.Set("DPoP", proof)
	}

	out.Header.Set("Authorization", scheme+" "+token.Access)
	return t.Next.RoundTrip(out)
}

// matches reports whether a URL is one this transport authenticates.
func (t *Transport) matches(u *url.URL) bool {
	if u == nil {
		return false
	}
	if u.Scheme+"://"+u.Host != t.Origin {
		return false
	}
	return strings.HasPrefix(u.Path, t.Prefix+"/")
}

// originOf reduces a base URL to scheme://host.
func originOf(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("网关地址 %q 无法解析: %w", base, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("网关地址 %q 缺少 scheme 或 host", base)
	}
	return u.Scheme + "://" + u.Host, nil
}

// replaceable reports whether a credential can be re-obtained after a 401.
//
// Only the machine credential can: it is bought again from the key pair this
// process holds. An anonymous credential has nothing to replace, and retrying
// would send the same credential-less request twice.
func replaceable(cred Credential) bool {
	return cred.Mode() == ModeMachine
}
