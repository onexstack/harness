// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package mcp

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/mcpauth"
	clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"
)

// These tests cover the half of the MCP credential story that has no other way
// to fail loudly.
//
// cobrax runs each tool call as a subprocess of this binary, so a tool that
// reaches OneX authenticates only if the credential survived the process
// boundary. It survives through the environment — and an environment variable
// that is written under one name and read under another is invisible: the
// subprocess simply does not authenticate, and the tool reports whatever the
// platform says to an anonymous caller.
//
// The names are therefore asserted as literals rather than by round-tripping
// through the same constants, which would agree with a typo.

// optionsFor builds the CLI options a user would have set with flags.
func optionsFor(gateway, accessKey, secretKey, label string) *clioptions.Options {
	opts := clioptions.NewOptions()
	opts.GatewayOptions.Addr = gateway
	opts.UserOptions.AccessKey = accessKey
	opts.UserOptions.SecretKey = secretKey
	opts.UserOptions.Label = label
	return opts
}

func TestCredentialEnvUsesTheNamesTheCliReads(t *testing.T) {
	env := credentialEnv(optionsFor(
		"http://gw.example.com:8889",
		"ak-abc", "sk-def", "colin-mbp",
	))

	assert.ElementsMatch(t, []string{
		"HARNESS_GATEWAY_ADDRESS=http://gw.example.com:8889",
		"HARNESS_USER_ACCESS_KEY=ak-abc",
		"HARNESS_USER_SECRET_KEY=sk-def",
		"HARNESS_USER_LABEL=colin-mbp",
	}, env)
}

// Only what is set is exported.
//
// An empty assignment is not the same as an absent one: `HARNESS_USER_SECRET_KEY=`
// is a variable that is *set*, so the subprocess's own configuration would be
// shadowed by a blank value rather than left alone.
func TestCredentialEnvOmitsWhatWasNotSet(t *testing.T) {
	env := credentialEnv(optionsFor("http://gw:8889", "", "", ""))

	assert.Equal(t, []string{"HARNESS_GATEWAY_ADDRESS=http://gw:8889"}, env)
	assert.NotContains(t, env, "HARNESS_USER_SECRET_KEY=")
	assert.NotContains(t, env, "HARNESS_USER_ACCESS_KEY=")
}

// The gateway has a default address, so it is always carried; the identity is
// not.
func TestCredentialEnvCarriesOnlyTheGatewayWhenNothingIsConfigured(t *testing.T) {
	env := credentialEnv(clioptions.NewOptions())

	require.Len(t, env, 1)
	assert.True(t, strings.HasPrefix(env[0], "HARNESS_GATEWAY_ADDRESS="), env[0])
	assert.Empty(t, credentialEnv(nil), "a missing options struct must not panic")
}

// The value is applied to this process so the children inherit it.
func TestApplyCredentialEnvSetsTheVariables(t *testing.T) {
	for _, name := range []string{
		"HARNESS_GATEWAY_ADDRESS", "HARNESS_USER_ACCESS_KEY", "HARNESS_USER_SECRET_KEY", "HARNESS_USER_LABEL",
	} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}

	o := &Options{credentials: staticCredentials(
		"HARNESS_GATEWAY_ADDRESS=http://gw:8889",
		"HARNESS_USER_ACCESS_KEY=ak-abc",
		"HARNESS_USER_SECRET_KEY=sk-def",
		"HARNESS_USER_LABEL=colin-mbp",
	)}
	require.NoError(t, o.applyCredentialEnv())

	assert.Equal(t, "http://gw:8889", os.Getenv("HARNESS_GATEWAY_ADDRESS"))
	assert.Equal(t, "ak-abc", os.Getenv("HARNESS_USER_ACCESS_KEY"))
	assert.Equal(t, "sk-def", os.Getenv("HARNESS_USER_SECRET_KEY"))
}

// A variable the operator already set wins.
//
// The supervisor that exported the credential meant it, and a flag on this
// command — or a credential the CLI resolved from somewhere else — must not
// silently take precedence for the child. It is also what makes the function
// idempotent: applying it twice leaves the same environment.
func TestApplyCredentialEnvDoesNotOverwriteWhatIsAlreadySet(t *testing.T) {
	t.Setenv("HARNESS_USER_ACCESS_KEY", "ak-from-the-environment")

	o := &Options{credentials: staticCredentials("HARNESS_USER_ACCESS_KEY=ak-from-a-flag")}
	require.NoError(t, o.applyCredentialEnv())

	assert.Equal(t, "ak-from-the-environment", os.Getenv("HARNESS_USER_ACCESS_KEY"))
}

// A malformed entry is skipped rather than turned into an assignment.
//
// These strings are built by this package, so a malformed one is a bug — but
// `os.Setenv` panics on a name containing "=", and a panic inside the MCP server
// would take down the listener rather than one tool call.
func TestApplyCredentialEnvIgnoresMalformedEntries(t *testing.T) {
	o := &Options{credentials: staticCredentials("", "no-equals-sign", "=no-name", "HARNESS_USER_LABEL=")}

	require.NotPanics(t, func() { require.NoError(t, o.applyCredentialEnv()) })
}

// staticCredentials is a fixed credential list, for the tests that are about
// what applyCredentialEnv does with one.
func staticCredentials(pairs ...string) func() []string {
	return func() []string { return pairs }
}

// The network transports refuse to start without a token.
//
// This is the whole point of mcpauth, asserted at the level the user meets it:
// the listener can write files, so an unauthenticated one is not a degraded
// service, it is a different one. The escape hatch is a flag, and it says so.
func TestGuardRefusesAnUnauthenticatedNetworkTransport(t *testing.T) {
	o := &Options{Addr: ":8090", IOStreams: streams()}

	_, err := o.guard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), "SSE")

	require.Error(t, err)
	assert.ErrorIs(t, err, mcpauth.ErrEmptyToken)
}

func TestGuardAllowsAnExplicitInsecureTransport(t *testing.T) {
	var warnings strings.Builder
	o := &Options{Addr: "127.0.0.1:8090", Insecure: true, IOStreams: streams()}
	o.ErrOut = &warnings

	handler, err := o.guard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), "SSE")

	require.NoError(t, err)
	assert.NotNil(t, handler, "the escape hatch must produce a working handler")

	// The escape hatch has to say what it is doing: a listener with no
	// authentication is not something to discover later, and the warning is the
	// only place the operator is told.
	assert.Contains(t, warnings.String(), "NO authentication")
	assert.Contains(t, warnings.String(), "127.0.0.1:8090", "the warning must name what is exposed")
}

// streams returns IOStreams whose output goes somewhere harmless.
func streams() genericiooptions.IOStreams {
	return genericiooptions.IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}}
}

// The token environment variable reaches the flag.
//
// # The bug this pins down
//
// pflag assigns a flag's default to its target when the flag is *registered*, so
// a literal default overwrites whatever the field already held. `mcp-token` was
// registered with `""` while the struct field had been set from
// HARNESS_MCP_TOKEN one line earlier — so the environment variable was read and
// then immediately discarded, and the server refused to start with a message
// telling the operator to set the very variable they had set.
//
// The default value is what is asserted, because that is what pflag writes: a
// literal here is the mistake, and DefValue is where it becomes visible without
// starting a server.
func TestTheTokenEnvironmentVariableReachesTheFlag(t *testing.T) {
	t.Setenv(mcpTokenEnv, "token-from-the-environment")

	cmd := NewCmdMCP(nil, streams(), nil)

	assert.Equal(t, "token-from-the-environment", cmd.Flags().Lookup("mcp-token").DefValue,
		"a literal default would have discarded the environment variable at registration")
}

// The credential is read when it is applied, not captured when the command was
// built.
//
// # The bug this pins down
//
// The command tree is built before cobra parses anything, so a credential read at
// construction time is read from an options struct whose fields are still empty.
// The value then travels to the tool subprocesses as nothing at all, and the
// server goes on believing it passed a credential along — the tools simply run
// unauthenticated, and the only symptom is a 401 from the platform much later,
// or a quota pre-check that quietly allows everything.
//
// What is asserted is that the list is produced by *calling the function* at this
// moment, and that it reflects state set after the command was built. A field
// holding a computed slice satisfies every other test in this file and fails this
// one.
func TestTheCredentialIsReadWhenItIsAppliedNotWhenTheCommandIsBuilt(t *testing.T) {
	opts := clioptions.NewOptions()

	// The state at the moment NewCmdMCP runs: nothing parsed yet. The gateway is
	// the default one; the identity is absent.
	before := credentialEnv(opts)
	require.NotContains(t, before, "HARNESS_USER_ACCESS_KEY=", "nothing is set before the flags are parsed")

	// The state by the time the server actually starts.
	opts.UserOptions.AccessKey = "ak-set-by-a-flag"
	opts.UserOptions.SecretKey = "sk-set-by-a-flag"

	var called int
	o := &Options{credentials: func() []string {
		called++
		return credentialEnv(opts)
	}}

	t.Setenv("HARNESS_USER_ACCESS_KEY", "")
	require.NoError(t, os.Unsetenv("HARNESS_USER_ACCESS_KEY"))

	require.NoError(t, o.applyCredentialEnv())

	assert.Equal(t, 1, called,
		"the credential must be produced by calling the function, not taken from a field computed at construction")
	assert.Equal(t, "ak-set-by-a-flag", os.Getenv("HARNESS_USER_ACCESS_KEY"))
}
