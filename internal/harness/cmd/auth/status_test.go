// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// sessionWithCache returns a Session backed by a temporary database, so the tests
// do not touch the developer's own ~/.harness.
func sessionWithCache(t *testing.T) *cmdutil.Session {
	t.Helper()

	t.Setenv("HOME", t.TempDir())

	path, err := store.DefaultPath()
	require.NoError(t, err)
	st, err := store.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: "http://gw.example.com:8889"})
	require.NoError(t, err)

	return &cmdutil.Session{Store: st, Gateway: gw}
}

// The cached row reported is the machine realm's.
//
// There is only one credential kind now, so the row a status line shows cannot
// be a stale leftover from another: the key names the only thing the CLI writes.
func TestTheReportedCachedTokenIsTheMachineRealm(t *testing.T) {
	session := sessionWithCache(t)
	seedCachedToken(t, session, "machine-token")

	got, ok := (&StatusOptions{}).localToken(session)
	require.True(t, ok)
	assert.Equal(t, "machine-token", got.Access)
}

func TestNoCachedTokenIsReportedAsSuch(t *testing.T) {
	session := sessionWithCache(t)

	_, ok := (&StatusOptions{}).localToken(session)
	assert.False(t, ok)
}

// A session with no database or no gateway has nothing to read, and must say so
// rather than panicking on the nil.
func TestReadingACacheThatIsNotThere(t *testing.T) {
	require.NotPanics(t, func() {
		_, ok := (&StatusOptions{}).localToken(&cmdutil.Session{})
		assert.False(t, ok)
	})
}

func seedCachedToken(t *testing.T, session *cmdutil.Session, token string) {
	t.Helper()

	require.NoError(t, session.Store.PutToken(&store.Token{
		Server:    auth.MachineRealm(session.Gateway),
		Token:     token,
		UserID:    "user-VHB4JX",
		Name:      "go.kong",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
		Scheme:    "DPoP",
	}))
}

// A rejected sign-in gets an instruction, not a restatement.
//
// The three failures worth acting on have different remedies, and the platform
// deliberately does not say which half of a credential pair was wrong — so the
// most this can do is name the remedy, which is the part the server cannot know.
func TestLoginFailuresAreExplained(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"nothing configured", auth.ErrLoginRequired, "密钥管理"},
		{"a lapsed membership", auth.ErrMembershipRequired, "会员"},
		{"a refused key", auth.ErrAKSKRejected, "secret-key"},
		{"something else, verbatim", errors.New("upstream is down"), "upstream is down"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := describeLoginFailure(tc.err)

			require.Error(t, got)
			assert.ErrorIs(t, got, tc.err, "the cause must survive, whoever branches on it")
			assert.Contains(t, got.Error(), tc.want)
		})
	}
}

// A duration is rendered the way a person reading one line wants it, and an
// already-expired token says so rather than showing a negative number.
func TestDurationsReadTheWayAPersonExpectsThem(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{-time.Minute, "已过期"},
		{0, "已过期"},
		{45 * time.Second, "45 秒"},
		{9*time.Minute + 59*time.Second, "9 分 59 秒"},
		{2 * time.Hour, "2 小时 0 分"},
		{time.Hour + 90*time.Second, "1 小时 1 分"},
	}

	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			assert.Equal(t, tc.want, humanDuration(tc.in))
		})
	}
}

// A multi-line error must not break a table row.
func TestAMultiLineErrorIsCollapsedForTheTable(t *testing.T) {
	assert.Equal(t, "first second", oneLine("first\nsecond"))
	assert.Equal(t, "trailing", oneLine("trailing\n"))
}

// A missing value reads as unknown rather than as a blank cell, which in a table
// of aligned columns is indistinguishable from a value that failed to render.
func TestMissingValuesReadAsUnknown(t *testing.T) {
	assert.Equal(t, "（未知）", orDash(""))
	assert.Equal(t, "go.kong", orDash("go.kong"))
	assert.Equal(t, "go.kong", firstNonEmpty("", "go.kong", "other"))
	assert.Equal(t, "", firstNonEmpty())
}

// The report writes the identity it was given, and does not go looking for one.
//
// `auth login` reports what it just established; a call to the platform there
// would be a second source of truth about the same fact, and would make the
// command fail on a network hiccup after it had already succeeded.
func TestReportingATokenWritesTheIdentityItWasGiven(t *testing.T) {
	session := sessionWithCache(t)

	for _, tc := range []struct {
		name    string
		token   auth.Token
		want    []string
		notWant []string
	}{
		{
			name: "a machine credential",
			token: auth.Token{
				Access:    tokenWithClaims(t, map[string]any{"x-user-id": "user-VHB4JX", "name": "孔令飞"}),
				Scheme:    "DPoP",
				Mode:      auth.ModeMachine,
				AKSKID:    "aksk-z79lvi",
				JKT:       "3cpMQdOqXyZ0123456789abcdefghijklmnopqrs",
				ExpiresAt: time.Now().Add(10 * time.Minute),
			},
			// The key identifier is reported shortened, and the thumbprint is
			// what the console shows for comparison — so both are asserted in
			// the form a user actually sees, not in full.
			want:    []string{"机器身份", "孔令飞", "aksk-z79lv…", "3cpMQdOq"},
			notWant: []string{"aksk-z79lvi"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			require.NoError(t, reportToken(&buf, session, tc.token))

			for _, want := range tc.want {
				assert.Contains(t, buf.String(), want)
			}
			for _, notWant := range tc.notWant {
				assert.NotContains(t, buf.String(), notWant)
			}
			// The token itself must never be printed: it is a credential, and
			// this output goes to terminals, log files and CI transcripts.
			assert.NotContains(t, buf.String(), tc.token.Access)
		})
	}
}

// tokenWithClaims builds a JWT-shaped string, for the display paths that read one.
//
// The signature is filler: nothing here verifies anything, and a real one would
// only be testing the standard library.
func tokenWithClaims(t *testing.T, claims map[string]any) string {
	t.Helper()

	payload, err := json.Marshal(claims)
	require.NoError(t, err)

	b64 := base64.RawURLEncoding.EncodeToString
	return b64([]byte(`{"alg":"RS256"}`)) + "." + b64(payload) + ".sig"
}
