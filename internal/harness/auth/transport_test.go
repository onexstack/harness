// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
)

// gatewayFor returns a Gateway pointed at a test server, plus the server.
func gatewayFor(t *testing.T, handler http.Handler) (*auth.Gateway, *httptest.Server) {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: srv.URL})
	require.NoError(t, err)
	return gw, srv
}

// The scope, which is the whole reason this type is safe to install globally.
//
// A transport that attached the credential indiscriminately would send the
// platform's token to every third party the CLI talks to — GitHub, a RAG
// backend, a company's Feishu tenant. Every request it made would still look
// correct, so nothing but a test like this one would notice.
func TestTheCredentialIsSentOnlyToTheGateway(t *testing.T) {
	var mu sync.Mutex
	sent := map[string]string{}

	record := func(key string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			// One entry per request, so a request that correctly carries no
			// credential cannot overwrite the one that does.
			sent[key+r.URL.Path] = r.Header.Get("Authorization")
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		}
	}

	gw, gwSrv := gatewayFor(t, record("gateway"))

	third := httptest.NewServer(record("third-party"))
	defer third.Close()

	transport, err := auth.NewTransport(http.DefaultTransport, gw, &fixedCredential{
		token: auth.Token{Access: "tok-123", Scheme: "Bearer", Mode: auth.ModeMachine},
	})
	require.NoError(t, err)
	client := &http.Client{Transport: transport}

	_, err = client.Get(gwSrv.URL + "/onex/agent/v1/usage")
	require.NoError(t, err)

	// Same origin, but outside the mount path. Origin matching alone would send
	// the credential here.
	_, err = client.Get(gwSrv.URL + "/healthz")
	require.NoError(t, err)

	// A different origin entirely, on a path that looks like ours.
	_, err = client.Get(third.URL + "/onex/agent/v1/usage")
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, "Bearer tok-123", sent["gateway/onex/agent/v1/usage"])
	assert.Empty(t, sent["gateway/healthz"],
		"the mount prefix is part of the scope: a path outside it is not a OneX request")
	assert.Empty(t, sent["third-party/onex/agent/v1/usage"],
		"the platform's credential must never reach a third party, whatever path it is asked for")
}

// A request with a body is retried with its body intact.
//
// net/http sets GetBody for the body types it recognises, which is what makes the
// replay possible at all; this asserts that the retry carries the payload rather
// than an empty reader — a retry that dropped a body would be accepted by the
// server and answered wrongly, which is far worse than a 401.
func TestARetriedRequestKeepsItsBody(t *testing.T) {
	var mu sync.Mutex
	bodies := []string{}
	calls := 0

	gw, srv := gatewayFor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		mu.Lock()
		calls++
		n := calls
		bodies = append(bodies, string(body))
		mu.Unlock()

		if n == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	transport, err := auth.NewTransport(http.DefaultTransport, gw, &countingCredential{})
	require.NoError(t, err)

	resp, err := (&http.Client{Transport: transport}).Post(
		srv.URL+"/onex/agent/v1/usage", "application/json", strings.NewReader(`{"a":1}`))
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, bodies, 2)
	assert.Equal(t, `{"a":1}`, bodies[0])
	assert.Equal(t, `{"a":1}`, bodies[1], "the retry must carry the payload, not an empty body")
}

// A machine credential must attach a proof alongside the token, and the proof
// must name the path the *service* sees.
//
// The gateway strips the mount prefix before forwarding, and the platform's
// verifier compares against what it sees. Signing the prefixed path would produce
// a proof that is correct in every visible way and refused every time.
func TestAMachineCredentialSignsTheUpstreamPath(t *testing.T) {
	var (
		gotPath  string
		gotAuth  string
		gotProof string
	)
	gw, srv := gatewayFor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotProof = r.Header.Get("DPoP")
		w.WriteHeader(http.StatusOK)
	}))

	key := clientKeyForTest(t)
	cred := &fixedCredential{
		token:  auth.Token{Access: "machine-tok", Scheme: "DPoP", Mode: auth.ModeMachine},
		prover: key,
	}

	transport, err := auth.NewTransport(http.DefaultTransport, gw, cred)
	require.NoError(t, err)

	_, err = (&http.Client{Transport: transport}).Get(srv.URL + "/onex/agent/v1/usage")
	require.NoError(t, err)

	assert.Equal(t, "/onex/agent/v1/usage", gotPath, "the wire path is the gateway's")
	assert.Equal(t, "DPoP machine-tok", gotAuth)
	require.NotEmpty(t, gotProof)

	// Verified against the upstream path, not the one that went on the wire.
	verifyProof(t, gotProof, "GET", "/v1/usage", "machine-tok")
}

// A 401 from the platform invalidates the cached credential and retries once.
//
// Once is the whole of it: a server that answered 401 twice would have been
// asked twice for the same thing, and a loop here would turn a refusal into an
// outage with a nicer name.
func TestA401RefreshesOnceAndDoesNotLoop(t *testing.T) {
	var mu sync.Mutex
	calls := 0

	gw, srv := gatewayFor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()

		if n == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	cred := &countingCredential{}
	transport, err := auth.NewTransport(http.DefaultTransport, gw, cred)
	require.NoError(t, err)

	resp, err := (&http.Client{Transport: transport}).Get(srv.URL + "/onex/agent/v1/usage")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, 2, calls, "one attempt plus exactly one retry")
	assert.Equal(t, 1, cred.invalidations(), "the cached credential must be dropped before the retry")
}

// A credential that cannot be replaced is not retried.
//
// Re-sending the same anonymous request would produce a second 401 and report it
// as though it were the first, which is one more request for no information.
func TestAnAnonymousRequestIsNotRetried(t *testing.T) {
	calls := 0
	gw, srv := gatewayFor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusUnauthorized)
	}))

	transport, err := auth.NewTransport(http.DefaultTransport, gw, auth.NewAnonymous())
	require.NoError(t, err)

	resp, err := (&http.Client{Transport: transport}).Get(srv.URL + "/onex/agent/v1/usage")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Equal(t, 1, calls)
}

// An anonymous credential sends the request unchanged.
//
// The local-only commands depend on this: they must work on a machine that has
// never logged in, and the platform's own 401 is a better answer than one
// invented here.
func TestAnonymousSendsNoCredential(t *testing.T) {
	var got string
	saw := false
	gw, srv := gatewayFor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		saw = true
		w.WriteHeader(http.StatusOK)
	}))

	transport, err := auth.NewTransport(http.DefaultTransport, gw, auth.NewAnonymous())
	require.NoError(t, err)

	_, err = (&http.Client{Transport: transport}).Get(srv.URL + "/onex/agent/v1/usage")
	require.NoError(t, err)

	require.True(t, saw)
	assert.Empty(t, got)
}

// Installing the transport twice must not stack, and building a gateway after an
// install must not panic.
//
// Both halves of this were real bugs, found by a test that built two sessions in
// one process. The first: InstallAuthenticated captured http.DefaultTransport as
// its base, so a second install wrapped the first and every request went out with
// two Authorization headers and two DPoP proofs — refused by the platform as a
// malformed request, pointing at the caller rather than at the second install.
// The second: NewGateway asserted http.DefaultTransport.(*http.Transport) to
// clone it, so after one install the default was this package's transport and the
// assertion panicked — a crash in a constructor, from calling it twice.
func TestInstallingTwiceIsANoOpAndDoesNotBreakNewGateway(t *testing.T) {
	var mu sync.Mutex
	headers := []string{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		headers = append(headers, r.Header.Values("Authorization")...)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: srv.URL})
	require.NoError(t, err)

	restore, err := auth.InstallAuthenticated(gw, &fixedCredential{
		token: auth.Token{Access: "tok-1", Scheme: "Bearer", Mode: auth.ModeMachine},
	})
	require.NoError(t, err)
	defer restore()

	// The second install, which used to stack.
	restore2, err := auth.InstallAuthenticated(gw, &fixedCredential{
		token: auth.Token{Access: "tok-1", Scheme: "Bearer", Mode: auth.ModeMachine},
	})
	require.NoError(t, err)
	defer restore2()

	// And a gateway built while this package's transport is the default, which
	// used to panic on the type assertion.
	second, err := auth.NewGateway(auth.GatewayOptions{Base: srv.URL})
	require.NoError(t, err, "building a gateway must not depend on what the default transport is")
	assert.NotNil(t, second)

	_, err = http.DefaultClient.Get(srv.URL + "/onex/agent/v1/usage")
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, headers, 1, "exactly one Authorization header, from exactly one layer")
	assert.Equal(t, "Bearer tok-1", headers[0])
}

// A request whose body cannot be replayed is not retried.
//
// net/http sets GetBody for the reader types it recognises. For any other body
// there is no way to send the same bytes twice, and a retry would go out with an
// *empty* body — which the server would accept and answer wrongly. That is far
// worse than the 401 it replaced, so the refusal has to be deliberate.
func TestARequestWithAnUnreplayableBodyIsNotRetried(t *testing.T) {
	calls := 0
	gw, srv := gatewayFor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusUnauthorized)
	}))

	transport, err := auth.NewTransport(http.DefaultTransport, gw, &countingCredential{})
	require.NoError(t, err)

	// An io.Reader the standard library does not recognise, so GetBody stays nil.
	body := struct{ io.Reader }{strings.NewReader(`{"a":1}`)}
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/onex/agent/v1/usage", body)
	require.NoError(t, err)
	require.Nil(t, req.GetBody, "this test is about the case where the body cannot be replayed")

	resp, err := (&http.Client{Transport: transport}).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Equal(t, 1, calls, "an unreplayable request must be sent once, not retried with an empty body")
}

// UpstreamPath is what a DPoP proof signs, and it is the same transformation the
// gateway performs on the way in.
//
// The two have to agree exactly: the proof covers the path the service sees, so a
// function that kept the prefix would produce a proof every deployment refuses,
// and one that stripped too much would produce a proof for a different route.
func TestUpstreamPathStripsTheMountAndTheService(t *testing.T) {
	cases := []struct {
		name   string
		prefix string
		path   string
		want   string
		ok     bool
	}{
		{"an agent route", "/onex", "/onex/agent/v1/usage", "/v1/usage", true},
		{"an iam route", "/onex", "/onex/iam/auth/login", "/auth/login", true},
		{"a deeper route", "/onex", "/onex/agent/v1/sessions/sess-1/messages", "/v1/sessions/sess-1/messages", true},
		{"a route directly under the service", "/onex", "/onex/agent/healthz", "/healthz", true},
		{"the prefix, without a service", "/onex", "/onex/agent", "", false},
		{"the prefix alone", "/onex", "/onex", "", false},
		{"a different mount", "/onex", "/other/agent/v1/usage", "", false},
		{"a bare path", "/onex", "/v1/usage", "", false},
		{"nothing at all", "/onex", "", "", false},
		{"a prefix that is a string prefix but not a path segment", "/onex", "/onexy/agent/v1", "", false},
		{"a deployment under another mount", "/test/onex", "/test/onex/agent/v1/usage", "/v1/usage", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := auth.UpstreamPath(tc.prefix, tc.path)

			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}

// NewClient attaches the credential, and builds a plain client when there is
// none to attach.
//
// The anonymous case is not a degenerate one: `auth status` and every local-only
// command go through it, and a client that refused to be built would give those
// commands an error path they do not need.
func TestNewClientAttachesTheCredentialWhenThereIsOne(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: srv.URL})
	require.NoError(t, err)

	for _, tc := range []struct {
		name string
		cred auth.Credential
		want string
	}{
		{"a machine token", &fixedCredential{
			token: auth.Token{Access: "tok", Scheme: "DPoP", Mode: auth.ModeMachine},
		}, "DPoP tok"},
		{"nothing", auth.NewAnonymous(), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen = nil

			client, err := auth.NewClient(gw, tc.cred, 0)
			require.NoError(t, err)

			resp, err := client.Get(srv.URL + "/onex/agent/v1/usage")
			require.NoError(t, err)
			defer resp.Body.Close()

			require.Len(t, seen, 1)
			assert.Equal(t, tc.want, seen[0])
		})
	}
}

// The two client constructors differ in exactly one way, and it is the one that
// decides whether a stream survives.
//
// http.Client.Timeout covers the whole exchange, body included. A client built
// for request/response therefore cannot carry a conversation: a run that takes
// minutes ends after thirty seconds with an error about a timeout, which reads
// like a network problem rather than like the wrong client.
func TestTheStreamingClientCarriesNoOverallDeadline(t *testing.T) {
	gw, err := auth.NewGateway(auth.GatewayOptions{Base: "http://127.0.0.1:1"})
	require.NoError(t, err)

	bounded, err := auth.NewClient(gw, &fixedCredential{
		token: auth.Token{Access: "tok", Scheme: "DPoP", Mode: auth.ModeMachine},
	}, 0)
	require.NoError(t, err)
	assert.Equal(t, auth.DefaultTimeout, bounded.Timeout,
		"a request/response client is bounded, and zero means the default rather than no bound")

	streaming, err := auth.NewStreamClient(gw, &fixedCredential{
		token: auth.Token{Access: "tok", Scheme: "DPoP", Mode: auth.ModeMachine},
	})
	require.NoError(t, err)
	assert.Zero(t, streaming.Timeout,
		"a stream's bound is the caller's context; a deadline here would truncate the response")

	// Both attach the credential, so the difference is the deadline and nothing
	// else — a stream client that quietly stopped authenticating would fail at
	// the platform rather than here.
	assert.NotNil(t, streaming.Transport)
}

// -----------------------------------------------------------------------------
// Test doubles
// -----------------------------------------------------------------------------

// fixedCredential returns one token and one prover, without any refresh logic.
type fixedCredential struct {
	token  auth.Token
	prover auth.Prover
}

func (c *fixedCredential) Mode() auth.Mode { return c.token.Mode }

func (c *fixedCredential) Token(context.Context) (auth.Token, error) { return c.token, nil }

func (c *fixedCredential) Invalidate() {}

func (c *fixedCredential) Prover() auth.Prover { return c.prover }

// countingCredential hands out a new token each time, so a retry is observably
// different from the first attempt.
type countingCredential struct {
	mu     sync.Mutex
	issued int
	drops  int
}

func (c *countingCredential) Mode() auth.Mode { return auth.ModeMachine }

func (c *countingCredential) Token(context.Context) (auth.Token, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.issued++
	return auth.Token{Access: "tok-" + itoa(c.issued), Scheme: "Bearer", Mode: auth.ModeMachine}, nil
}

func (c *countingCredential) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.drops++
}

func (c *countingCredential) Prover() auth.Prover { return nil }

func (c *countingCredential) invalidations() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.drops
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
