// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

// LoginOptions carries what `auth login` needs beyond the global flags.
type LoginOptions struct {
	genericiooptions.IOStreams
}

// NewCmdLogin returns the `auth login` command.
func NewCmdLogin(f cmdutil.Factory, streams genericiooptions.IOStreams) *cobra.Command {
	o := &LoginOptions{IOStreams: streams}

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Exchange the access key pair for a token and verify it",
		Long: `Exchange the access key pair for a token and verify it.

The credential comes from --user.access-key with --user.secret-key, or from
HARNESS_USER_ACCESS_KEY with HARNESS_USER_SECRET_KEY. A half-supplied pair is an
error, not a reason to run anonymously.

The command proves the credential works before reporting success, so a "logged
in" line means a machine token was actually obtained.`,
		Example: `  # An access key pair from the console's 「密钥管理」 page
  harness auth login --user.access-key ak-xxxx --user.secret-key sk-xxxx

  # In CI, with the pair in the environment
  export HARNESS_USER_ACCESS_KEY=ak-xxxx HARNESS_USER_SECRET_KEY=sk-xxxx
  harness auth login`,
		Args:              cobra.NoArgs,
		DisableAutoGenTag: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return o.run(cmd.Context(), f)
		},
	}

	return cmd
}

func (o *LoginOptions) run(ctx context.Context, f cmdutil.Factory) error {
	session := f.Session()
	defer session.Close()

	// No CredErr check here: Session.Login reports a configured-but-broken
	// credential through RequireCredential, and only ErrLoginRequired needs the
	// console hint below.
	token, err := session.Login(ctx)
	if err != nil {
		return describeLoginFailure(err)
	}
	if err := reportToken(o.Out, session, token); err != nil {
		return err
	}
	return nil
}

// describeLoginFailure turns the credential errors into something a user can act
// on, and passes everything else through.
func describeLoginFailure(err error) error {
	switch {
	case errors.Is(err, auth.ErrLoginRequired):
		return fmt.Errorf("%w\n"+
			"未配置凭据：请在控制台「账号 → 密钥管理」创建一把密钥，"+
			"然后设置 HARNESS_USER_ACCESS_KEY / HARNESS_USER_SECRET_KEY（或对应 flag）", err)
	case errors.Is(err, auth.ErrMembershipRequired):
		return fmt.Errorf("%w\n"+
			"AK/SK 是会员能力，且闸门在**使用时**也校验：订阅失效后，正在跑的集成会在一个令牌周期内停摆", err)
	case errors.Is(err, auth.ErrDeviceLimitReached):
		return fmt.Errorf("%w\n"+
			"设备数由会员档位决定：请在控制台「账号 → 密钥管理」删除一把不再使用的密钥，或升级会员", err)
	case errors.Is(err, auth.ErrAKSKRejected):
		return fmt.Errorf("%w\n"+
			"请核对控制台里那把密钥的 access-key 与 secret-key（secret 只在创建时显示一次），"+
			"并确认它没有被停用", err)
	default:
		return err
	}
}
