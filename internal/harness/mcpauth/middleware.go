// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package mcpauth guards the network transports of the harness MCP server.
//
// # What the exposure actually is
//
// `harness mcp` exposes the command tree as tools a model can call, and several
// of those tools write files: `create` renders a scaffold into the working
// directory, `convention` and `standard` write their own outputs. Over `stdio`
// the only caller is the process that spawned it, which is a boundary the
// operating system already enforces. Over `sse` and `streamable-http` there is a
// listening socket, and `--addr :8090` binds every interface.
//
// Without a token, that socket is a way for anything that can reach the port to
// write files as the user who started it. The check here is therefore not
// ceremony: it is the difference between "the assistant I started can scaffold a
// project" and "anything on this network can".
//
// # Why a static bearer token and not the platform credential
//
// The caller of an MCP server is not a user; it is a program the user started —
// an IDE, an agent runtime — and it needs no more than "may you use this
// listener". Making it present a OneX token would require the runtime to hold
// one and to refresh it, for a check that would be no stronger: possession of the
// listener token is already the whole question.
//
// It is compared in constant time for the reason the platform compares its own
// internal tokens that way: a comparison that returns early on the first wrong
// byte leaks the token one byte at a time to a caller who can time it.
package mcpauth

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
)

// HeaderName is the header the token is read from.
const HeaderName = "Authorization"

// RequireToken wraps a handler so that only a caller presenting the token
// reaches it.
//
// An empty token is an error at construction rather than a passthrough: this
// package exists to make an unauthenticated listener impossible, and a
// constructor that quietly produced one would be the mistake it is meant to
// prevent. A deployment that genuinely wants no token uses the CLI's explicit
// escape hatch and says so on stderr.
func RequireToken(token string) (func(http.Handler) http.Handler, error) {
	// harness:ignore code-quality-r04: whitespace-only token is invalid
	if strings.TrimSpace(token) == "" {
		return nil, ErrEmptyToken
	}

	want := []byte("Bearer " + token)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := []byte(r.Header.Get(HeaderName))
			if subtle.ConstantTimeCompare(got, want) != 1 {
				// The realm names where the credential comes from, so a client
				// that got it wrong has something to go on beyond a 401.
				w.Header().Set("WWW-Authenticate", `Bearer realm="harness-mcp"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

// Chain applies middleware to a handler, outermost first.
func Chain(next http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		next = middlewares[i](next)
	}
	return next
}

// ErrEmptyToken is returned by RequireToken for an empty token.
var ErrEmptyToken = errors.New(
	"MCP 网络传输需要一个访问令牌：请用 --mcp-token 或 HARNESS_MCP_TOKEN 设置；" +
		"确实要在无鉴权下监听（例如只绑 loopback）时，显式加 --mcp-insecure")
