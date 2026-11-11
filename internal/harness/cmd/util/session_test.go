// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package util_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"
)

// The credential reaches a request only if the address was built by the package
// that knows how to build one.
//
// # The failure this exists for
//
// Authentication is attached by a RoundTripper, and it attaches the credential
// only to requests whose origin *and* path match the gateway — deliberately, so
// that the same process can talk to GitHub and a RAG backend without leaking a
// platform token to them. The cost of that scoping is that a request addressed to
// OneX by hand still goes out — just without the credential. It fails with a 401
// from a correctly-configured deployment, and every other part of the system
// looks right.
//
// Nothing prevents that today except the shape of the code: every OneX address in
// this repository is built by `auth.Gateway.URL`, whose only callers are the
// credential providers and the platform client. This test is what keeps that
// true, because the next integration point will not know it was a rule.
//
// # Why a source scan rather than a runtime check
//
// A runtime check would have to observe a request that should not exist. The
// question here is about code that has not been written yet, and the only place
// that question can be answered is the source.
func TestOnlyTheClientPackagesWriteOnexPaths(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")

	// The packages allowed to spell a OneX path. Each builds one for a reason the
	// other cannot: `auth` mints and revokes credentials, which by definition
	// cannot be authenticated by the credential transport, and `onex` is the
	// platform client — the one place a request is *supposed* to go through it.
	allowed := map[string]bool{
		filepath.Join("internal", "harness", "auth"): true,
		filepath.Join("internal", "harness", "onex"): true,
	}

	// Directories that are not this repository's Go source: generated protobuf
	// stubs, vendored code, and the embeddable templates (which are Go *templates*
	// and not valid Go, so a scan would be reading something else entirely).
	skipped := map[string]bool{
		filepath.Join("internal", "harness", "tpl"): true,
		"third_party": true,
	}

	var offenders []string

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			if skipped[rel] || info.Name() == "node_modules" || info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}

		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if allowed[filepath.Dir(rel)] {
			return nil
		}

		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		// The literal, and only it: `auth` builds the prefix from a configuration
		// field and joins the service name at run time, so this string does not
		// appear even where OneX paths are constructed legitimately.
		if strings.Contains(string(body), `"/onex/`) {
			offenders = append(offenders, rel)
		}
		return nil
	})
	require.NoError(t, err)

	assert.Empty(t, offenders,
		"这些文件手写了 OneX 路径。手写的地址不会带上凭据——请求照发，服务端回 401，"+
			"而部署看起来完全正常。请改为经 cmdutil.Factory.Session() → onex.Client，"+
			"把它需要的端点加进 internal/harness/onex。")
}

// The scan is not vacuous.
//
// A walk that skipped every directory, or a suffix test that matched nothing,
// would pass while checking nothing — the failure mode of every source scan. The
// assertion below is that the walk reached files this test knows are there.
func TestTheSourceScanReachesTheSource(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")

	var goFiles int
	require.NoError(t, filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			goFiles++
		}
		return nil
	}))

	assert.Greater(t, goFiles, 100,
		"the scan must see the repository's Go sources, or it is asserting nothing")

	// And the guard itself would fire: a hand-written path is what it looks for.
	assert.True(t, strings.Contains(`u := gw + "/onex/agent/v1/usage"`, `"/onex/`),
		"the literal this test searches for must be the one a hand-written path uses")
}

// removedCredentialEnv is every variable the CLI used to accept and no longer
// does. The list is duplicated here on purpose: a test that derives it from the
// implementation cannot notice a name being dropped from both.
var removedCredentialEnv = []string{
	"HARNESS_USER_TOKEN",
	"HARNESS_USER_USERNAME",
	"HARNESS_USER_PASSWORD",
	"HARNESS_USER_SECRET_ID",
	"HARNESS_USER_CLIENT_CERTIFICATE",
	"HARNESS_USER_CLIENT_KEY",
}

func clearRemovedCredentialEnv(t *testing.T) {
	t.Helper()
	for _, name := range removedCredentialEnv {
		t.Setenv(name, "")
	}
}

func TestRemovedCredentialConfigurationIsReported(t *testing.T) {
	clearRemovedCredentialEnv(t)
	t.Setenv("HARNESS_USER_TOKEN", "a-removed-credential")

	err := cmdutil.RemovedCredentialError()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "HARNESS_USER_TOKEN")
	assert.Contains(t, err.Error(), "--user.access-key",
		"the message must name the credential that replaced it")
}

func TestNoRemovedCredentialConfigurationIsQuiet(t *testing.T) {
	clearRemovedCredentialEnv(t)

	assert.NoError(t, cmdutil.RemovedCredentialError())
}

// A user who set a removed variable keeps the local commands and loses the
// platform ones, with the reason on the platform path rather than an anonymous
// 401.
func TestARemovedVariableIsRememberedOnTheSession(t *testing.T) {
	clearRemovedCredentialEnv(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HARNESS_USER_SECRET_ID", "ak-from-the-old-name")

	opts := clioptions.NewOptions()
	opts.GatewayOptions.Addr = "http://127.0.0.1:1"

	session := cmdutil.NewSession(opts)
	defer session.Close()

	require.Error(t, session.CredErr)
	assert.Equal(t, auth.ModeAnonymous, session.Cred.Mode(),
		"a broken configuration must not turn into a credential")

	_, err := session.Client()
	require.Error(t, err)
	assert.ErrorIs(t, err, session.CredErr, "the recorded cause must be the one reported")
}

// A rejected address is reported as itself, not as a missing credential.
//
// This is the bug that sent a user who had passed --user.access-key to set the
// environment variable with the same value: a broken gateway leaves Cred
// anonymous, and a caller that only looked at the mode could not tell the two
// causes apart.
func TestRequireCredentialReportsTheConfigurationErrorFirst(t *testing.T) {
	clearRemovedCredentialEnv(t)
	t.Setenv("HOME", t.TempDir())

	opts := clioptions.NewOptions()
	opts.GatewayOptions.Addr = "https://onex.example.com/test/onex?x=1"
	opts.UserOptions.AccessKey = "ak-test"
	opts.UserOptions.SecretKey = "sk-test"

	session := cmdutil.NewSession(opts)
	defer session.Close()

	require.Error(t, session.CredErr, "a query string is not a mount address")
	_, err := session.RequireCredential()
	require.Error(t, err)
	assert.ErrorIs(t, err, session.CredErr)
	assert.NotErrorIs(t, err, auth.ErrLoginRequired,
		"telling the user to set a credential they set is the thing this replaces")
}

// With nothing configured the answer is the other one: not logged in.
func TestRequireCredentialWithoutConfigurationSaysNotLoggedIn(t *testing.T) {
	clearRemovedCredentialEnv(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HARNESS_USER_ACCESS_KEY", "")
	t.Setenv("HARNESS_USER_SECRET_KEY", "")

	opts := clioptions.NewOptions()
	opts.GatewayOptions.Addr = "https://onex.example.com"

	session := cmdutil.NewSession(opts)
	defer session.Close()

	require.NoError(t, session.CredErr)
	_, err := session.RequireCredential()
	assert.ErrorIs(t, err, auth.ErrLoginRequired)
}
