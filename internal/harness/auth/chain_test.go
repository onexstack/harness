// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
)

// gatewayForResolve returns a gateway pointed at a name that nothing serves.
//
// Resolve never makes a request — it builds a credential, and the credential
// talks only when asked for a token — so the address does not have to exist. That
// is the property worth having: choosing a credential cannot fail because the
// platform is down.
func gatewayForResolve(t *testing.T) *auth.Gateway {
	t.Helper()

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: "http://127.0.0.1:1"})
	require.NoError(t, err)
	return gw
}

func TestResolvePicksTheCredentialTheConfigurationNames(t *testing.T) {
	gw := gatewayForResolve(t)

	cases := []struct {
		name string
		opts auth.ResolveOptions
		want auth.Mode
	}{
		{
			name: "an access key pair is the machine credential",
			opts: auth.ResolveOptions{Gateway: gw, AccessKey: "ak", SecretKey: "sk"},
			want: auth.ModeMachine,
		},
		{
			name: "nothing configured is anonymous, not an error",
			opts: auth.ResolveOptions{Gateway: gw},
			want: auth.ModeAnonymous,
		},
		{
			// The local-only commands have to work on a machine that has never
			// heard of OneX, so having no address is only an error once something
			// needs one.
			name: "nothing configured and no gateway is still anonymous",
			opts: auth.ResolveOptions{},
			want: auth.ModeAnonymous,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.ClientKeyPath = filepath.Join(t.TempDir(), "key.pem")

			cred, err := auth.Resolve(tc.opts)
			require.NoError(t, err)
			assert.Equal(t, tc.want, cred.Mode())
		})
	}
}

// The key file is created for the machine credential and for nothing else.
//
// A run that never uses AK/SK must not leave a private key on disk, and that is
// a property of where the construction happens rather than of the loader — so it
// is asserted here, where the choice is made.
func TestResolveCreatesTheClientKeyOnlyForTheMachineCredential(t *testing.T) {
	gw := gatewayForResolve(t)

	for _, tc := range []struct {
		name string
		opts auth.ResolveOptions
		want bool
	}{
		{
			name: "an access key pair",
			opts: auth.ResolveOptions{Gateway: gw, AccessKey: "ak", SecretKey: "sk"},
			want: true,
		},
		{
			name: "nothing configured",
			opts: auth.ResolveOptions{Gateway: gw},
			want: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "nested", "key.pem")
			tc.opts.ClientKeyPath = path

			_, err := auth.Resolve(tc.opts)
			require.NoError(t, err)

			_, statErr := os.Stat(path)
			if tc.want {
				assert.NoError(t, statErr, "a machine credential cannot exist without its key")
			} else {
				assert.ErrorIs(t, statErr, os.ErrNotExist,
					"a run that does not use an access key must not leave a private key behind")
			}
		})
	}
}

// A half-configured credential is refused rather than ignored.
//
// Somebody who typed one of the two halves meant to configure a machine
// identity; continuing anonymously would fail later with a 401 that says
// nothing about the typo.
func TestResolveRefusesHalfConfiguredCredentials(t *testing.T) {
	gw := gatewayForResolve(t)

	cases := []struct {
		name string
		opts auth.ResolveOptions
	}{
		{name: "an access key with no secret", opts: auth.ResolveOptions{Gateway: gw, AccessKey: "ak"}},
		{name: "a secret with no access key", opts: auth.ResolveOptions{Gateway: gw, SecretKey: "sk"}},
		{name: "a blank secret beside a real access key", opts: auth.ResolveOptions{Gateway: gw, AccessKey: "ak", SecretKey: "  "}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.ClientKeyPath = filepath.Join(t.TempDir(), "key.pem")

			_, err := auth.Resolve(tc.opts)

			require.Error(t, err, "a half-configured credential must not resolve to anything")
			assert.Contains(t, err.Error(), "成对")
		})
	}
}

// A key pair cannot be used without an address, and says so.
//
// The alternative — building one against a placeholder — turns "you have not
// configured an address" into "you cannot reach localhost", which is a different
// and much longer search.
func TestResolveNeedsAnAddressForTheKeyPair(t *testing.T) {
	_, err := auth.Resolve(auth.ResolveOptions{
		AccessKey:     "ak",
		SecretKey:     "sk",
		ClientKeyPath: filepath.Join(t.TempDir(), "key.pem"),
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "网关地址")
}

// The default label identifies the installation, not just the hostname: the
// owner's binding list is per access key, and two machines can share a name.
func TestTheDefaultLabelNamesTheMachineAndItsKey(t *testing.T) {
	key, err := auth.LoadOrCreateClientKey(filepath.Join(t.TempDir(), "key.pem"))
	require.NoError(t, err)

	label := auth.DefaultLabel(key)

	assert.True(t, strings.HasPrefix(label, "harness"), "label = %q", label)
	thumbprint := key.Thumbprint()
	require.NotEmpty(t, thumbprint)
	assert.Contains(t, label, thumbprint[:8])
}

// Two client keys must not produce the same label, whatever the hostname is.
func TestTheDefaultLabelIsUniquePerClientKey(t *testing.T) {
	dir := t.TempDir()
	first, err := auth.LoadOrCreateClientKey(filepath.Join(dir, "one.pem"))
	require.NoError(t, err)
	second, err := auth.LoadOrCreateClientKey(filepath.Join(dir, "two.pem"))
	require.NoError(t, err)

	assert.NotEqual(t, auth.DefaultLabel(first), auth.DefaultLabel(second))
}
