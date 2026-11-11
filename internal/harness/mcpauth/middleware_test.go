// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package mcpauth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/mcpauth"
)

// reached is the handler under test: it answers 200 and says so, so a test can
// tell "the request was refused" from "the request arrived and did something".
func reached() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("reached"))
	})
}

func TestOnlyTheRightTokenReachesTheHandler(t *testing.T) {
	middleware, err := mcpauth.RequireToken("s3cr3t")
	require.NoError(t, err)

	handler := mcpauth.Chain(reached(), middleware)

	cases := []struct {
		name   string
		header string
		want   int
	}{
		{"the token", "Bearer s3cr3t", http.StatusOK},
		{"no header at all", "", http.StatusUnauthorized},
		{"a different token", "Bearer other", http.StatusUnauthorized},
		{"the token in the wrong scheme", "Basic s3cr3t", http.StatusUnauthorized},
		{"the raw token with no scheme", "s3cr3t", http.StatusUnauthorized},
		// A prefix is the mistake a comparison that used strings.HasPrefix would
		// accept, and it is exactly what an attacker would try first.
		{"a prefix of the token", "Bearer s3cr", http.StatusUnauthorized},
		{"the token with a suffix", "Bearer s3cr3tX", http.StatusUnauthorized},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/sse", nil)
			if tc.header != "" {
				req.Header.Set(mcpauth.HeaderName, tc.header)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			assert.Equal(t, tc.want, w.Code)
			if tc.want == http.StatusOK {
				assert.Equal(t, "reached", w.Body.String())
			} else {
				assert.NotEqual(t, "reached", w.Body.String(), "a refused request must not reach the tools")
				assert.Contains(t, w.Header().Get("WWW-Authenticate"), "harness-mcp")
			}
		})
	}
}

// An empty token is refused at construction, not turned into a passthrough.
//
// This is the whole point: a constructor that quietly returned the handler
// unchanged would make the insecure listener reachable by writing
// `--mcp-token=""`, which is the mistake this package exists to catch.
func TestAnEmptyTokenIsAnErrorNotAPassthrough(t *testing.T) {
	for _, token := range []string{"", "   ", "\t"} {
		t.Run(token, func(t *testing.T) {
			middleware, err := mcpauth.RequireToken(token)

			require.Error(t, err)
			assert.ErrorIs(t, err, mcpauth.ErrEmptyToken)
			assert.Nil(t, middleware, "no middleware must be handed back to install")
		})
	}
}

// Chain applies middleware outermost first, which is the order a reader expects
// and the order the CLI's single middleware does not currently exercise.
func TestChainAppliesInOrder(t *testing.T) {
	var order []string

	mark := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}

	handler := mcpauth.Chain(reached(), mark("outer"), mark("inner"))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Equal(t, []string{"outer", "inner"}, order)
	assert.Equal(t, http.StatusOK, w.Code)
}
