// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/onexstack/onexstack/pkg/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// fakeStore is the token cache without SQLite.
type fakeStore struct {
	mu   sync.Mutex
	rows map[string]*store.Token
	puts int
}

func newFakeStore() *fakeStore { return &fakeStore{rows: map[string]*store.Token{}} }

func (s *fakeStore) GetToken(server string) (*store.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[server]
	if !ok {
		return nil, store.ErrNotFound
	}
	return ptr.Clone(row), nil
}

func (s *fakeStore) PutToken(t *store.Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[t.Server] = ptr.Clone(t)
	s.puts++
	return nil
}

func (s *fakeStore) DeleteToken(server string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rows, server)
	return nil
}

// iamStub is a stand-in for the exchange endpoint.
type iamStub struct {
	// exchanges counts calls to the exchange path.
	exchanges int32
	// logins counts calls to the login path.
	logins int32
	// refreshes counts calls to the refresh path.

	// reply lets a test shape the answer.
	exchange func(w http.ResponseWriter, r *http.Request)
	login    func(w http.ResponseWriter, r *http.Request)
	refresh  func(w http.ResponseWriter, r *http.Request)
}

func (s *iamStub) handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/onex/iam/v1/aksk/token", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&s.exchanges, 1)
		if s.exchange != nil {
			s.exchange(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accessToken":"machine-token","tokenType":"DPoP","expiresIn":600,"AKSKID":"aksk-1"}`))
	})

	mux.HandleFunc("/onex/iam/auth/login", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&s.logins, 1)
		if s.login != nil {
			s.login(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accessToken":"session-token","refreshToken":"refresh-token","expiresIn":7200,"user":{"id":"user-1","username":"go.kong"}}`))
	})

	mux.HandleFunc("/onex/iam/auth/refresh", func(w http.ResponseWriter, r *http.Request) {
		if s.refresh != nil {
			s.refresh(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accessToken":"refreshed-token","refreshToken":"refresh-token-2","expiresIn":7200,"user":{"id":"user-1"}}`))
	})

	return mux
}

// newStubGateway starts the stub and returns a gateway pointed at it.
func newStubGateway(t *testing.T, stub *iamStub) *auth.Gateway {
	t.Helper()

	srv := httptest.NewServer(stub.handler())
	t.Cleanup(srv.Close)

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: srv.URL})
	require.NoError(t, err)
	return gw
}

// machineCredential builds an AK/SK credential against the stub.
func machineCredential(t *testing.T, gw *auth.Gateway, cache auth.TokenStore, now func() time.Time) auth.Credential {
	t.Helper()

	key := clientKeyForTest(t)
	cred, err := auth.NewAKSK(auth.AKSKOptions{
		Gateway:   gw,
		AccessKey: "ak-1",
		SecretKey: "sk-1",
		Label:     "test",
		Key:       key,
		Store:     cache,
		Now:       now,
	})
	require.NoError(t, err)
	return cred
}

func TestTheExchangeProducesAMachineToken(t *testing.T) {
	stub := &iamStub{}
	gw := newStubGateway(t, stub)

	var seenBody map[string]string
	var seenProof string
	var seenMethod, seenPath string
	stub.exchange = func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&seenBody)
		seenProof = r.Header.Get("DPoP")
		seenMethod, seenPath = r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accessToken":"machine-token","tokenType":"DPoP","expiresIn":600,"AKSKID":"aksk-1"}`))
	}

	now := time.Now()
	cred := machineCredential(t, gw, newFakeStore(), func() time.Time { return now })

	token, err := cred.Token(context.Background())
	require.NoError(t, err)

	assert.Equal(t, auth.ModeMachine, cred.Mode())
	assert.Equal(t, auth.ModeMachine, token.Mode)
	assert.Equal(t, "machine-token", token.Access)
	assert.Equal(t, "DPoP", token.Scheme, "the scheme comes from the response, not from a guess")
	assert.Equal(t, "aksk-1", token.AKSKID)
	assert.NotEmpty(t, token.JKT, "the binding thumbprint is what the console shows")
	assert.True(t, token.RefreshAt.Before(token.ExpiresAt), "a token is replaced before it dies")
	assert.NotNil(t, cred.Prover(), "a machine credential must be able to sign a proof")

	// What went on the wire. The path is the service's, and the proof names it —
	// the gateway strips `/onex/iam` before forwarding, so a proof signed over
	// the prefixed path would be refused by every deployment.
	assert.Equal(t, "/onex/iam/v1/aksk/token", seenPath)
	assert.Equal(t, map[string]string{"accessKey": "ak-1", "secretKey": "sk-1", "label": "test"}, seenBody)
	verifyProof(t, seenProof, seenMethod, "/v1/aksk/token", "")
}

// A token in the cache is a token that is not re-bought.
//
// This is what keeps a `harness mcp` session — one subprocess per tool call —
// under the exchange endpoint's attempt ceiling.
func TestACachedTokenIsReusedAndAPersistedOneIsPickedUp(t *testing.T) {
	stub := &iamStub{}
	gw := newStubGateway(t, stub)
	cache := newFakeStore()

	now := time.Now()
	cred := machineCredential(t, gw, cache, func() time.Time { return now })

	_, err := cred.Token(context.Background())
	require.NoError(t, err)
	_, err = cred.Token(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int32(1), atomic.LoadInt32(&stub.exchanges), "a live cached token must not be re-bought")

	// A second process: same store, fresh credential.
	fresh := machineCredential(t, gw, cache, func() time.Time { return now })
	token, err := fresh.Token(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "machine-token", token.Access)
	assert.Equal(t, int32(1), atomic.LoadInt32(&stub.exchanges),
		"a token another process bought must be reused rather than bought again")
}

// The token is replaced while it still works, not once it has stopped.
//
// The margin is the whole reason the ordinary path never sees a 401, and it is
// set from the lifetime the server reported rather than from a constant.
func TestTheTokenIsReplacedBeforeItExpires(t *testing.T) {
	stub := &iamStub{}
	gw := newStubGateway(t, stub)
	cache := newFakeStore()

	base := time.Now()
	now := base
	cred := machineCredential(t, gw, cache, func() time.Time { return now })

	first, err := cred.Token(context.Background())
	require.NoError(t, err)
	require.Equal(t, int32(1), atomic.LoadInt32(&stub.exchanges))

	// Ten minutes reported, so the replacement falls at eight. Just before it,
	// the token is still the one in hand.
	now = first.RefreshAt.Add(-time.Second)
	again, err := cred.Token(context.Background())
	require.NoError(t, err)
	assert.Equal(t, first.Access, again.Access)
	assert.Equal(t, int32(1), atomic.LoadInt32(&stub.exchanges), "a token inside its margin must not be replaced early")

	// A second past it, and the credential goes back for another — while the old
	// one is still valid for another two minutes, which is the point.
	now = first.RefreshAt.Add(time.Second)
	require.True(t, now.Before(first.ExpiresAt), "the replacement must happen while the old token still works")

	_, err = cred.Token(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int32(2), atomic.LoadInt32(&stub.exchanges))
}

// Concurrent callers buy one token between them.
func TestConcurrentCallersExchangeOnce(t *testing.T) {
	stub := &iamStub{}
	gw := newStubGateway(t, stub)

	now := time.Now()
	cred := machineCredential(t, gw, newFakeStore(), func() time.Time { return now })

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := cred.Token(context.Background())
			assert.NoError(t, err)
		}()
	}
	wg.Wait()

	assert.Equal(t, int32(1), atomic.LoadInt32(&stub.exchanges),
		"fifty askers must not spend fifty of the exchange ceiling")
}

// The four answers worth acting on are turned into errors a caller can branch on.
func TestExchangeFailuresAreTranslated(t *testing.T) {
	cases := []struct {
		name   string
		status int
		code   string
		want   error
	}{
		{"a refused key", http.StatusUnauthorized, auth.CodeAKSKCredentialInvalid, auth.ErrAKSKRejected},
		{"a refused proof", http.StatusUnauthorized, auth.CodeAKSKProofInvalid, auth.ErrProofRejected},
		{"too many attempts", http.StatusTooManyRequests, auth.CodeAKSKExchangeRateLimited, auth.ErrExchangeLimited},
		{"a lapsed membership", http.StatusForbidden, auth.CodeMembershipRequired, auth.ErrMembershipRequired},
		{
			"a device beyond the tier's cap",
			http.StatusPreconditionFailed,
			auth.CodeAKSKDeviceLimitReached,
			auth.ErrDeviceLimitReached,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &iamStub{}
			gw := newStubGateway(t, stub)
			stub.exchange = func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprintf(w, `{"code":%q,"message":"nope"}`, tc.code)
			}

			cred := machineCredential(t, gw, newFakeStore(), time.Now)
			_, err := cred.Token(context.Background())

			require.Error(t, err)
			assert.ErrorIs(t, err, tc.want, "the code is the only thing that says which remedy applies")
		})
	}
}

// An answer this client does not recognise is reported as it came.
//
// A 500 from the gateway is not one of the four, and inventing a category for it
// would hide the message that says what actually broke.
func TestAnUnrecognisedExchangeFailureIsReportedVerbatim(t *testing.T) {
	stub := &iamStub{}
	gw := newStubGateway(t, stub)
	stub.exchange = func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream is down", http.StatusBadGateway)
	}

	cred := machineCredential(t, gw, newFakeStore(), time.Now)
	_, err := cred.Token(context.Background())

	require.Error(t, err)
	assert.NotErrorIs(t, err, auth.ErrAKSKRejected)
	assert.Contains(t, err.Error(), "502", "the status is the diagnosis here")
}

// Invalidate drops the cache, which is what the transport does after a 401.
func TestInvalidateForcesAnotherExchange(t *testing.T) {
	stub := &iamStub{}
	gw := newStubGateway(t, stub)

	now := time.Now()
	cred := machineCredential(t, gw, newFakeStore(), func() time.Time { return now })

	_, err := cred.Token(context.Background())
	require.NoError(t, err)
	require.Equal(t, int32(1), atomic.LoadInt32(&stub.exchanges))

	cred.Invalidate()

	_, err = cred.Token(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int32(2), atomic.LoadInt32(&stub.exchanges),
		"a credential the server refused must not be handed out again")
}

// A cache that cannot be written is not a failed login.
//
// The token in hand works. Losing the cache costs one more exchange later, and
// reporting it would turn a read-only directory into an authentication failure.
func TestAFailingCacheDoesNotFailTheExchange(t *testing.T) {
	stub := &iamStub{}
	gw := newStubGateway(t, stub)

	cred := machineCredential(t, gw, failingStore{}, time.Now)

	token, err := cred.Token(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "machine-token", token.Access)
}

type failingStore struct{}

func (failingStore) GetToken(string) (*store.Token, error) {
	return nil, errors.New("disk is read-only")
}
func (failingStore) PutToken(*store.Token) error { return errors.New("disk is read-only") }
func (failingStore) DeleteToken(string) error    { return errors.New("disk is read-only") }
