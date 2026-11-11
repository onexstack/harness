// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package agent

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"
)

// The question comes from exactly one place, and a command that cannot tell
// which is a command that sends the wrong thing.
func TestTheQuestionComesFromExactlyOnePlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "question.md")
	require.NoError(t, os.WriteFile(path, []byte("  从文件里来的问题\n\n"), 0o600))

	cases := []struct {
		name string
		opts AskOptions
		args []string
		want string
	}{
		{"the argument", AskOptions{}, []string{"从参数来"}, "从参数来"},
		{"a file, trimmed", AskOptions{File: path}, nil, "从文件里来的问题"},
		{"the argument, verbatim", AskOptions{}, []string{"  从参数来  "}, "  从参数来  "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := tc.opts

			require.NoError(t, o.complete(tc.args))
			assert.Equal(t, tc.want, o.question)
		})
	}
}

// Giving both is ambiguous, not "the file wins": a user who typed a question and
// also pointed at a file meant one of them, and guessing wrong sends the other.
func TestGivingBothSourcesIsRefused(t *testing.T) {
	o := &AskOptions{File: filepath.Join(t.TempDir(), "q.md")}

	err := o.complete([]string{"从参数来"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--file")
}

func TestNoQuestionAtAllIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts AskOptions
		args []string
	}{
		{"nothing", AskOptions{}, nil},
		{"whitespace is nothing", AskOptions{}, []string{"   "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := tc.opts

			err := o.complete(tc.args)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "问题", "the message must say what is missing")
		})
	}
}

// A file that is not there is reported as such, rather than as an empty question.
func TestAMissingFileIsReported(t *testing.T) {
	o := &AskOptions{File: filepath.Join(t.TempDir(), "nope.md")}

	err := o.complete(nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "读取问题文件失败")
}

// A configuration error is reported as itself, not as a missing credential.
//
// The command used to test only the credential's mode, which is anonymous both
// when nothing was configured and when what was configured was rejected. A user
// who had passed --user.access-key was therefore told to set it.
func TestARejectedConfigurationIsNotReportedAsNotLoggedIn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, name := range []string{
		"HARNESS_USER_TOKEN", "HARNESS_USER_USERNAME", "HARNESS_USER_PASSWORD",
		"HARNESS_USER_SECRET_ID", "HARNESS_USER_CLIENT_CERTIFICATE", "HARNESS_USER_CLIENT_KEY",
	} {
		t.Setenv(name, "")
	}

	opts := clioptions.NewOptions()
	opts.GatewayOptions.Addr = "https://onex.example.com/test/onex?x=1"
	opts.UserOptions.AccessKey = "ak-test"
	opts.UserOptions.SecretKey = "sk-test"

	f := cmdutil.NewFactory(opts)
	session := f.Session()
	defer session.Close()
	require.Error(t, session.CredErr, "a query string is not a mount address")

	o := &AskOptions{
		question:  "hi",
		IOStreams: genericiooptions.IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
	}
	err := o.run(context.Background(), f)

	require.Error(t, err)
	assert.ErrorIs(t, err, session.CredErr, "the cause must survive to the user")
	assert.NotErrorIs(t, err, auth.ErrLoginRequired,
		"the credential was configured; what failed was the address")
}

// Every platform refusal this command can meet gets an instruction, because
// "forbidden" and "quota exceeded" have different remedies and only the client
// knows which of them a deployment is likely to have.
func TestPlatformRefusalsAreExplained(t *testing.T) {
	// Built the way the platform sends one: a status and an envelope whose code
	// is the only part a program may branch on.
	platformError := func(status int, code string) error {
		return auth.NewAPIError(http.MethodPost, "/v1/sessions", status,
			[]byte(`{"code":"`+code+`","message":"nope"}`))
	}

	cases := []struct {
		name string
		err  error
		want string
	}{
		{"a route machines may not reach", platformError(403, auth.CodeMachineScope), "machine-paths"},
		{"a lapsed membership", platformError(403, auth.CodeMembershipRequired), "会员"},
		{"a spent allowance", platformError(429, auth.CodeTierRateLimited), "auth status"},
		{"a refused credential", platformError(401, auth.CodeTokenInvalid), "auth login"},
		{"something else, verbatim", assert.AnError, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := describeFailure(tc.err)

			require.Error(t, got)
			assert.ErrorIs(t, got, tc.err, "the cause survives, whoever branches on it")
			if tc.want != "" {
				assert.Contains(t, got.Error(), tc.want)
			}
		})
	}
}
