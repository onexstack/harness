// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// The OneX services the CLI addresses, by the name the gateway routes on.
//
// They are spelled here rather than passed as literals so that "which service
// serves /auth/login" has one answer in this repository. The names are the
// gateway's, not the binaries': `iam` and `agent`, which map to
// ox-iam-apiserver and ox-agent-apiserver behind `/onex/<name>/`.
const (
	ServiceIAM   = "iam"
	ServiceAgent = "agent"
)

// DefaultGatewayPrefix is the path the gateway mounts the platform under when
// the configured address names no path of its own.
//
// Production mounts `/onex`; the test deployment mounts `/test/onex`, which is
// why the prefix is derived from the address rather than being one of two
// hardcoded cases. A CLI that could not follow a deployment would be a CLI that
// only works against one of them.
const DefaultGatewayPrefix = "/onex"

// DefaultTimeout bounds one call to the platform.
//
// Thirty seconds: long enough for a login that hashes a password, short enough
// that a wedged connection surfaces as an error rather than a hang. It is not
// the bound for a streaming agent run — those are made by their own client, not
// through this one.
const DefaultTimeout = 30 * time.Second

// Gateway addresses the OneX platform and makes the calls that *obtain* a
// credential.
//
// # Why these calls bypass the credential transport
//
// Everything else the CLI sends is authenticated by the RoundTripper in
// transport.go, which asks a Credential for a token. The requests that fetch
// that token cannot go through it — the transport would ask the credential for a
// token in order to fetch the token — so this type carries its own plain client.
//
// The separation is also what keeps the two halves honest: this client's requests
// carry an AK/SK in a body or a password in a body, and the transport's requests
// carry a bearer token. Neither can leak into the other's shape by accident.
type Gateway struct {
	// Base is the gateway's origin, scheme and host with the port if one was
	// given — e.g. http://42.193.227.205:8889. It never carries a path: a path in
	// the configured address becomes Prefix.
	Base string
	// Prefix is the mount path: /onex for production, /test/onex for a
	// deployment that publishes that address, or whatever DefaultGatewayPrefix
	// says when the address names none.
	Prefix string

	client *http.Client
}

// Address is the full mount address — origin plus prefix.
//
// A deployment on the default mount is reported without the prefix, which is
// deliberate twice over: it is how the address was configured in almost every
// case, and MachineRealm keys the token cache on this string, so collapsing
// `https://host/onex` onto `https://host` keeps an existing cache valid instead
// of forcing one extra exchange per machine. A non-default mount is spelled out,
// which is what keeps two deployments on one host from sharing tokens.
func (g *Gateway) Address() string {
	if g == nil {
		return ""
	}
	if g.Prefix == "" || g.Prefix == DefaultGatewayPrefix {
		return g.Base
	}
	return g.Base + g.Prefix
}

// GatewayOptions configures [NewGateway]. The zero value is usable except for
// Base.
type GatewayOptions struct {
	Base    string
	Prefix  string
	Timeout time.Duration
	// InsecureSkipTLSVerify disables certificate verification. It exists because
	// a local gateway often has a self-signed certificate and there is no
	// in-cluster CA to name, and it is not the default.
	InsecureSkipTLSVerify bool
	// CAFile is a PEM bundle to verify the gateway against. It is the right way
	// to trust a private CA, and it is mutually exclusive with the flag above in
	// intent if not in code.
	CAFile string
}

// NewGateway builds a client for the platform at opts.Base.
//
// An empty address is an error rather than a default: there is no address that
// is right for every deployment, and defaulting to one would turn "you have not
// configured a gateway" into "you cannot reach localhost", which is a different
// and much longer search.
func NewGateway(opts GatewayOptions) (*Gateway, error) {
	base := strings.TrimSpace(opts.Base)
	if base == "" {
		return nil, fmt.Errorf("未配置 OneX 网关地址：请设置 HARNESS_GATEWAY_ADDRESS 或 --gateway.address")
	}

	u, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("网关地址 %q 不是合法的 URL: %w", base, err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("网关地址 %q 缺少 scheme：应为 http:// 或 https://", base)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("网关地址 %q 缺少主机名", base)
	}
	switch {
	case u.User != nil:
		// The address is published to everyone; a credential in it would be a
		// secret in a place nobody thinks to redact.
		return nil, fmt.Errorf("网关地址 %q 带了用户信息：凭据请用 --user.access-key / --user.secret-key", base)
	case u.RawQuery != "" || u.Fragment != "":
		return nil, fmt.Errorf("网关地址 %q 带了 query 或 fragment：只应为 scheme://host[:port][/mount]", base)
	case u.Opaque != "":
		return nil, fmt.Errorf("网关地址 %q 不是分层的 URL：只应为 scheme://host[:port][/mount]", base)
	case strings.Contains(strings.ToLower(u.EscapedPath()), "%2f"):
		// An encoded slash is not a separator to URL parsing but is one to every
		// proxy in between; a prefix built from it would not be the prefix the
		// gateway routes on.
		return nil, fmt.Errorf("网关地址 %q 的路径里含转义的斜杠（%%2F）：挂载路径不能这样表达", base)
	}

	// The path an operator publishes is the mount path — `https://host/test/onex`
	// is a deployment, not a mistake. Taking it as the prefix is what makes the
	// address the single source of truth: there is no second flag to contradict
	// it, and the transport's scope check and the DPoP `htu` both already consume
	// Gateway.Prefix, so nothing downstream needs to know where it came from.
	//
	// A base with a path used to be refused because the path would live in
	// neither the origin nor the prefix. That premise is gone: Base is now the
	// origin alone and the path becomes the prefix.
	mount := strings.Trim(u.Path, "/")
	if mount != "" {
		for segment := range strings.SplitSeq(mount, "/") {
			if segment == "" || segment == "." || segment == ".." {
				return nil, fmt.Errorf("网关地址 %q 的挂载路径 %q 不合法", base, "/"+mount)
			}
		}
	}

	explicit := "/" + strings.Trim(strings.TrimSpace(opts.Prefix), "/")
	if explicit == "/" {
		// "/" names no mount; treat it as "use the default" rather than building
		// URLs that start `//agent/…`.
		explicit = ""
	}
	derived := ""
	if mount != "" {
		derived = "/" + mount
	}

	var prefix string
	switch {
	case explicit != "" && derived != "" && explicit != derived:
		return nil, fmt.Errorf(
			"网关地址 %q 的挂载路径 %q 与配置的前缀 %q 不一致：只保留一个来源", base, derived, explicit)
	case explicit != "":
		prefix = explicit
	case derived != "":
		prefix = derived
	default:
		prefix = DefaultGatewayPrefix
	}

	transport := plainTransport()
	if opts.InsecureSkipTLSVerify || opts.CAFile != "" {
		tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12} //nolint:gosec // version bounded below; verification is the point
		tlsConfig.InsecureSkipVerify = opts.InsecureSkipTLSVerify
		if opts.CAFile != "" {
			pem, err := os.ReadFile(opts.CAFile)
			if err != nil {
				return nil, fmt.Errorf("读取 CA 文件失败: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, fmt.Errorf("CA 文件 %s 里没有可用的证书", opts.CAFile)
			}
			tlsConfig.RootCAs = pool
		}
		transport.TLSClientConfig = tlsConfig
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	return &Gateway{
		// u.Host keeps the port and, for IPv6, the brackets a URL needs;
		// u.Hostname() would drop both.
		Base:   scheme + "://" + u.Host,
		Prefix: prefix,
		client: &http.Client{Transport: transport, Timeout: timeout},
	}, nil
}

// URL builds the address of an operation: the gateway origin, the mount prefix,
// the service name, and the operation's *upstream* path.
//
// The path argument is the one the service itself registers — `/v1/usage`,
// `/auth/login` — not the prefixed form a caller of this method sees. The
// gateway strips what this function adds, and the service compares against what
// is left; a caller that passed the prefixed path would address a route that does
// not exist.
//
// The same distinction is what a DPoP proof's `htu` must carry, which is why
// [UpstreamPath] exists next to this: one function adds the prefix, the other
// takes it off, and the proof needs the second.
func (g *Gateway) URL(service, path string) string {
	if path == "" || path[0] != '/' {
		path = "/" + path
	}
	return g.Base + g.Prefix + "/" + service + path
}

// UpstreamPath removes the gateway prefix and the service name from a path, and
// reports whether it was one of ours.
//
// `/onex/agent/v1/usage` becomes `/v1/usage`. It is the inverse of [Gateway.URL]
// and it is what a DPoP proof signs: the gateway is configured with
// `strip_listen_path: true`, so this is the path the service sees and therefore
// the path its verifier compares against.
//
// The refusal case matters as much as the conversion: a path that is not under
// the prefix is not a OneX request, and a caller that treated one as though it
// were would sign proofs for third-party requests — which is the front half of
// leaking a credential to them.
func UpstreamPath(prefix, path string) (string, bool) {
	p := "/" + strings.Trim(prefix, "/")
	if !strings.HasPrefix(path, p+"/") {
		return "", false
	}

	rest := path[len(p)+1:]
	i := strings.IndexByte(rest, '/')
	if i < 0 {
		// `/onex/agent` with nothing after the service name. There is no
		// upstream path to name, and the service it would reach is ambiguous
		// enough that guessing is worse than refusing.
		return "", false
	}
	return rest[i:], true
}

// plainTransport returns an unauthenticated transport that does not stack.
//
// # Why this is not simply http.DefaultTransport
//
// http.DefaultTransport is a package-level variable, and this package replaces it
// (see InstallAuthenticated). So "clone the default transport" is only correct
// before the first install: afterwards the default *is* this package's transport,
// and cloning it would build a client that attaches the credential twice — or,
// with a bare type assertion, panic outright. Both were live bugs here, and the
// second is what a test found.
//
// A fresh *http.Transport with the standard-library defaults is what the gateway
// client and the credential transport both need as their base: neither is
// supposed to authenticate anything by itself. When the process's default
// transport is still the standard one, its clone is used instead, so a deployment
// that has customised it (a proxy, a custom dialer) keeps that behaviour.
func plainTransport() *http.Transport {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		return t.Clone()
	}
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

// Do sends one request over the gateway's own unauthenticated client and decodes
// a JSON response into out.
//
// It is used for the two calls that *obtain* a credential, which by definition
// cannot be authenticated by it. Callers that need a credential attached send
// through auth.Client instead and land in the package-level [Do], which is the
// same code with a different client.
func (g *Gateway) Do(req *http.Request, out any) error {
	// The upstream path, so that a failure names the operation without naming
	// the deployment. It is derived rather than passed because this method is
	// handed the prefixed URL by construction.
	path, _ := UpstreamPath(g.Prefix, req.URL.Path)
	return Do(g.client, req, path, out)
}

// Do sends one request and decodes a JSON response into out.
//
// path is the operation's upstream path — `/v1/usage`, the one the service
// registers, not the gateway-prefixed URL. It is what a failure reports, since
// the full address is the deployment's and the reader already knows it. An empty
// path falls back to naming no operation at all.
//
// # Why the error decoding lives here and nowhere else
//
// OneX answers a failure with `{"code": "...", "message": "..."}`, and the code is
// the only part a program can branch on — the message is prose. Decoding it in one
// function means every caller in this repository sees the same [APIError], rather
// than each one parsing the envelope slightly differently and one of them getting
// a field name wrong in a way only a production failure would reveal.
func Do(client *http.Client, req *http.Request, path string, out any) error {
	req.Header.Set("Accept", "application/json")
	if req.Body != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := client.Do(req)
	if err != nil {
		return NewRequestError(path, err)
	}
	defer resp.Body.Close()

	// Bounded rather than io.ReadAll: an error page from a proxy in front of the
	// gateway is not a platform response, and a CLI that read an unbounded body
	// into memory would be the thing that fails.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("读取 %s 的响应失败: %w", path, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return NewAPIError(req.Method, path, resp.StatusCode, body)
	}

	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("解析 %s 的响应失败: %w", path, err)
	}
	return nil
}

// APIError is a refusal from the platform, decoded from its error envelope.
//
// # The shape, and why decoding it is worth the code
//
// OneX answers a failure with `{"code":"Unauthenticated.AKSKCredentialInvalid",
// "message":"…"}`. The code is a stable identifier — the message is prose meant
// for a human and is free to change — and it is the only thing that tells the
// difference between "your secret key is wrong" and "you are exchanging too
// often", which have different remedies. A client that reported the HTTP status
// alone would collapse them into 401 and 429 with no explanation.
type APIError struct {
	Method string
	Path   string
	Status int
	Code   string
	// Message is the server's own prose. It is shown to the user as-is: it is
	// written to be user-safe, and paraphrasing it would invent a second source
	// of truth about the same failure.
	Message string
	// Body is the raw response, kept for the case where the envelope did not
	// parse — a gateway 502 is HTML, and "unexpected status 502" with the first
	// bytes of what came back is a far shorter search than the same message
	// alone.
	Body string
}

func (e *APIError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.Status, e.Body)
	}
	if e.Message == "" {
		return fmt.Sprintf("%s %s: HTTP %d %s", e.Method, e.Path, e.Status, e.Code)
	}
	return fmt.Sprintf("%s %s: HTTP %d %s: %s", e.Method, e.Path, e.Status, e.Code, e.Message)
}

// NewAPIError decodes the platform's error envelope, falling back to the raw
// body when there is not one.
func NewAPIError(method, path string, status int, body []byte) *APIError {
	err := &APIError{Method: method, Path: path, Status: status}

	var envelope struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &envelope) == nil && envelope.Code != "" {
		err.Code = envelope.Code
		err.Message = envelope.Message
		return err
	}

	snippet := strings.TrimSpace(string(body))
	if len(snippet) > 200 {
		snippet = snippet[:200] + "…"
	}
	err.Body = snippet
	return err
}

// Error codes this client branches on, as the platform spells them.
//
// The full names are used rather than a shortened form because they are wire
// values: a typo here is a branch that never fires, and it fails by returning the
// generic error rather than by failing to compile.
const (
	CodeTokenInvalid            = "Unauthenticated.TokenInvalid"
	CodeAKSKCredentialInvalid   = "Unauthenticated.AKSKCredentialInvalid"
	CodeAKSKProofInvalid        = "Unauthenticated.AKSKProofInvalid"
	CodeMachineScope            = "Forbidden.MachineScope"
	CodeMembershipRequired      = "Forbidden.MembershipRequired"
	CodeAKSKExchangeRateLimited = "ResourceExhausted.AKSKExchangeRateLimited"
	CodeTierRateLimited         = "ResourceExhausted.TierRateLimited"
	// The account's membership tier already has its allowed number of devices
	// (access keys). It is a precondition on the account, not a rate limit:
	// retrying changes nothing, and the remedy is to delete a key or upgrade.
	CodeAKSKDeviceLimitReached = "FailedPrecondition.AKSKDeviceLimitReached"
)
