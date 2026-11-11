// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package onex is the harness CLI's client for the OneX platform.
//
// # Where it sits
//
// internal/harness/auth decides *who* the CLI is and attaches that to requests;
// this package says *what* it asks for. The split matters because the two change
// for different reasons: a new endpoint touches this package, a new credential
// type touches the other, and neither should be able to break the other by
// accident.
//
// # Why it is not a generated client
//
// OneX publishes OpenAPI for all nine services, and generating a client from it
// would be the right answer for a program that used much of the surface. This one
// uses a handful of endpoints, from a repository that cannot import the platform's
// Go packages — and a generated client would be thousands of lines to review for
// behaviour nobody calls. The endpoints here are written out, with their field
// names checked against the proto rather than guessed.
//
// When the CLI starts driving the agent conversation surface, this is the package
// that should grow — and that is the point at which generating one becomes worth
// reconsidering.
package onex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
)

// Client makes authenticated calls to the OneX platform.
type Client struct {
	gateway *auth.Gateway
	// http attaches the credential and bounds each exchange. It is built by
	// auth.NewClient so that the scoping — gateway origin, mount prefix, proof
	// per request — has one implementation rather than a second copy here.
	http *http.Client
	// stream attaches the credential and imposes no overall deadline, for the one
	// call whose response stays open. A single client cannot do both: Timeout
	// covers the body, so a bounded client would cut a conversation off after
	// thirty seconds. See auth.NewStreamClient.
	stream *http.Client
	cred   auth.Credential
}

// New builds a client over a connection that carries cred.
//
// A nil credential yields a client that sends nothing. That is a usable state on
// purpose: `harness auth status` must be able to report "you are not logged in"
// without itself requiring a login.
func New(gateway *auth.Gateway, cred auth.Credential) (*Client, error) {
	bounded, err := auth.NewClient(gateway, cred, auth.DefaultTimeout)
	if err != nil {
		return nil, err
	}
	streaming, err := auth.NewStreamClient(gateway, cred)
	if err != nil {
		return nil, err
	}
	return &Client{gateway: gateway, http: bounded, stream: streaming, cred: cred}, nil
}

// Credential reports which credential this client presents.
func (c *Client) Credential() auth.Credential { return c.cred }

// Gateway exposes the addressing, for callers that build a URL themselves.
func (c *Client) Gateway() *auth.Gateway { return c.gateway }

// get performs an authenticated GET against a service's upstream path.
//
// The path is the *service's* — `/v1/usage` — not the prefixed form. The gateway
// adds the prefix and strips it again, and a caller that passed the prefixed path
// would address a route that does not exist. See auth.Gateway.URL.
func (c *Client) get(ctx context.Context, service, path string, query url.Values, out any) error {
	target := c.gateway.URL(service, path)
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("构建请求失败: %w", err)
	}

	// The package-level Do rather than the gateway's, because this request needs
	// a credential attached and the gateway's client is deliberately plain. Both
	// paths land in the same decoder, which is the point of it being a function.
	// path is the service's own, so a failure names the operation rather than the
	// deployment's address.
	return auth.Do(c.http, req, path, out)
}

// send performs one request and hands back the response, still open.
//
// It exists for the caller that cannot use [Client.get]: a streaming response is
// read incrementally, so the body must not be consumed and closed inside a
// helper. Success and failure are still one function, though — a failure is
// decoded into the platform's error envelope here, so that the caller reads a
// stream or receives an [auth.APIError] and never has to look at a status code.
//
// The returned body belongs to the caller and must be closed.
func (c *Client) send(ctx context.Context, client *http.Client, method, service, path string, body []byte) (*http.Response, error) {
	target := c.gateway.URL(service, path)

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, fmt.Errorf("构建请求失败: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, auth.NewRequestError(path, err)
	}

	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return resp, nil
	}

	// Bounded, like auth.Do's read: an error page from a proxy in front of the
	// gateway is not a platform response.
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 %s 的响应失败: %w", req.URL.Path, err)
	}
	return nil, auth.NewAPIError(method, path, resp.StatusCode, raw)
}

// post is send with the bounded client, for the requests that expect a message
// back rather than a stream.
func (c *Client) post(ctx context.Context, service, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("编码请求失败: %w", err)
	}

	resp, err := c.send(ctx, c.http, http.MethodPost, service, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("读取 %s 的响应失败: %w", path, err)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("解析 %s 的响应失败: %w", path, err)
	}
	return nil
}

// IsUnauthenticated reports whether err is the platform saying the caller holds
// no usable credential.
//
// Being anonymous is not an error in this client — a local command is allowed to
// be — so the conversion happens where the command knows it needed a token.
func IsUnauthenticated(err error) bool {
	var api *auth.APIError
	if !errors.As(err, &api) {
		return false
	}
	return api.Status == http.StatusUnauthorized || api.Code == auth.CodeTokenInvalid
}

// IsMachineScope reports whether err is the platform refusing a machine
// credential a route it was not opened to.
//
// It is worth its own predicate because the cause is always a deployment
// decision rather than a client mistake: the route is missing from that service's
// `auth.machine-paths`. A message that said only "forbidden" would send the
// reader looking at their key.
func IsMachineScope(err error) bool {
	var api *auth.APIError
	return errors.As(err, &api) && api.Code == auth.CodeMachineScope
}

// IsQuotaExhausted reports whether err is the platform's own quota refusal.
func IsQuotaExhausted(err error) bool {
	var api *auth.APIError
	return errors.As(err, &api) && api.Code == auth.CodeTierRateLimited
}

// IsMembershipRequired reports whether err is the platform saying the account has
// no active membership.
func IsMembershipRequired(err error) bool {
	var api *auth.APIError
	return errors.As(err, &api) && api.Code == auth.CodeMembershipRequired
}

// IsDeviceLimitReached reports whether err is the platform refusing an access
// key because the account's tier already has its allowed number of devices.
//
// It is separate from IsMembershipRequired on purpose: a lapsed membership is
// "buy a plan", while this is "you have a plan and it covers fewer machines than
// you are using" — the remedy is to delete a key or upgrade, not to subscribe.
func IsDeviceLimitReached(err error) bool {
	var api *auth.APIError
	return errors.As(err, &api) && api.Code == auth.CodeAKSKDeviceLimitReached
}
