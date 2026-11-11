// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
)

// The address an operator publishes is the whole address, mount path included.
//
// The test deployment lives under /test/onex, and a CLI that could only express
// an origin could not reach it at all. The path therefore becomes the prefix
// rather than being refused, and Base is the origin alone so that the transport's
// scope check and Gateway.URL are built from the same two pieces.
func TestGatewayAddressCarriesTheMountPrefix(t *testing.T) {
	tests := []struct {
		name    string
		addr    string
		base    string
		prefix  string
		address string
	}{
		{
			name:    "a non-default mount is spelled out",
			addr:    "https://onex.example.com/test/onex",
			base:    "https://onex.example.com",
			prefix:  "/test/onex",
			address: "https://onex.example.com/test/onex",
		},
		{
			name:    "no path means the default mount",
			addr:    "https://onex.example.com",
			base:    "https://onex.example.com",
			prefix:  "/onex",
			address: "https://onex.example.com",
		},
		{
			name:    "a trailing slash is not a mount",
			addr:    "https://onex.example.com/",
			base:    "https://onex.example.com",
			prefix:  "/onex",
			address: "https://onex.example.com",
		},
		{
			name:    "the default mount is displayed without its prefix",
			addr:    "https://onex.example.com/onex",
			base:    "https://onex.example.com",
			prefix:  "/onex",
			address: "https://onex.example.com",
		},
		{
			name:    "port is kept in the origin",
			addr:    "https://onex.example.com:8443/test/onex/",
			base:    "https://onex.example.com:8443",
			prefix:  "/test/onex",
			address: "https://onex.example.com:8443/test/onex",
		},
		{
			name:    "IPv6 brackets survive",
			addr:    "https://[::1]:8443/test/onex",
			base:    "https://[::1]:8443",
			prefix:  "/test/onex",
			address: "https://[::1]:8443/test/onex",
		},
		{
			name:    "scheme is normalized, host is not",
			addr:    "HTTPS://Onex.Example.COM/test/onex",
			base:    "https://Onex.Example.COM",
			prefix:  "/test/onex",
			address: "https://Onex.Example.COM/test/onex",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gw, err := auth.NewGateway(auth.GatewayOptions{Base: tt.addr})
			require.NoError(t, err)

			assert.Equal(t, tt.base, gw.Base)
			assert.Equal(t, tt.prefix, gw.Prefix)
			assert.Equal(t, tt.address, gw.Address())
		})
	}
}

// An address that is not an address is refused with a message about the address.
//
// Every one of these used to fail somewhere else — a 401 from a correctly
// configured deployment, or an empty field nobody looked at.
func TestGatewayAddressRejections(t *testing.T) {
	tests := []struct {
		name string
		addr string
		want string
	}{
		{name: "missing scheme", addr: "onex.example.com", want: "scheme"},
		{name: "missing host", addr: "https://", want: "主机名"},
		{name: "query string", addr: "https://onex.example.com/test/onex?x=1", want: "query"},
		{name: "fragment", addr: "https://onex.example.com/test/onex#frag", want: "query"},
		{name: "userinfo", addr: "https://user:pass@onex.example.com/test/onex", want: "用户信息"},
		{name: "dot segment", addr: "https://onex.example.com/a/../test/onex", want: "不合法"},
		{name: "encoded slash", addr: "https://onex.example.com/test%2Fonex", want: "%2F"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := auth.NewGateway(auth.GatewayOptions{Base: tt.addr})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

// A programmatic prefix is allowed to stand alone, but it may not contradict the
// address: two sources of truth that disagree would build URLs for a mount the
// operator did not name.
func TestGatewayExplicitPrefix(t *testing.T) {
	t.Run("alone", func(t *testing.T) {
		gw, err := auth.NewGateway(auth.GatewayOptions{
			Base:   "https://onex.example.com",
			Prefix: "test/onex",
		})
		require.NoError(t, err)
		assert.Equal(t, "/test/onex", gw.Prefix)
		assert.Equal(t, "https://onex.example.com/test/onex", gw.Address())
	})

	t.Run("agreeing", func(t *testing.T) {
		gw, err := auth.NewGateway(auth.GatewayOptions{
			Base:   "https://onex.example.com/test/onex",
			Prefix: "/test/onex",
		})
		require.NoError(t, err)
		assert.Equal(t, "/test/onex", gw.Prefix)
	})

	t.Run("conflicting", func(t *testing.T) {
		_, err := auth.NewGateway(auth.GatewayOptions{
			Base:   "https://onex.example.com/test/onex",
			Prefix: "/onex",
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "不一致")
	})
}

// URL adds the prefix and UpstreamPath takes it off; the DPoP proof signs the
// second, so the two have to agree on what the mount is.
func TestGatewayURLAndUpstreamPathAgree(t *testing.T) {
	gw, err := auth.NewGateway(auth.GatewayOptions{Base: "https://onex.example.com/test/onex"})
	require.NoError(t, err)

	url := gw.URL(auth.ServiceAgent, "/v1/usage")
	assert.Equal(t, "https://onex.example.com/test/onex/agent/v1/usage", url)

	upstream, ok := auth.UpstreamPath(gw.Prefix, "/test/onex/agent/v1/usage")
	require.True(t, ok)
	assert.Equal(t, "/v1/usage", upstream)
}

// Two deployments on one host mint different tokens; the cache key has to say so.
func TestMachineRealmSeparatesMounts(t *testing.T) {
	defaultMount, err := auth.NewGateway(auth.GatewayOptions{Base: "https://onex.example.com"})
	require.NoError(t, err)
	explicitDefault, err := auth.NewGateway(auth.GatewayOptions{Base: "https://onex.example.com/onex"})
	require.NoError(t, err)
	testMount, err := auth.NewGateway(auth.GatewayOptions{Base: "https://onex.example.com/test/onex"})
	require.NoError(t, err)

	assert.Equal(t, "https://onex.example.com#machine", auth.MachineRealm(defaultMount),
		"the production key must not change, or every machine exchanges once more")
	assert.Equal(t, auth.MachineRealm(defaultMount), auth.MachineRealm(explicitDefault),
		"the same mount, however it was spelled, is one cache entry")
	assert.NotEqual(t, auth.MachineRealm(defaultMount), auth.MachineRealm(testMount))
}

// The credential follows the prefix without a second setting.
//
// The transport matches a request by origin and prefix; with Base reduced to the
// origin and the prefix taken from the path, a request built by Gateway.URL still
// matches — and one that did not would be an anonymous request to the right host,
// which the platform answers with a 401 three layers away from the cause.
func TestTheCredentialReachesAMountUnderPrefix(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: srv.URL + "/test/onex"})
	require.NoError(t, err)
	require.Equal(t, "/test/onex", gw.Prefix)

	client, err := auth.NewClient(gw, &fixedCredential{token: auth.Token{
		Access: "tok", Scheme: "Bearer", Mode: auth.ModeMachine,
	}}, time.Second)
	require.NoError(t, err)

	req, err := http.NewRequest(http.MethodGet, gw.URL(auth.ServiceAgent, "/v1/usage"), nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, "/test/onex/agent/v1/usage", gotPath)
	assert.Equal(t, "Bearer tok", gotAuth)
}
