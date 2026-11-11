// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"fmt"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

// LogoutOptions carries what `auth logout` needs.
type LogoutOptions struct {
	// PurgeKey removes this machine's client key file as well.
	//
	// It is not the default because removing it costs the next exchange a rebind,
	// and a rebind notifies the key's owner and evicts whatever other machine was
	// bound. Signing out is not a request to change machines.
	PurgeKey bool

	genericiooptions.IOStreams
}

// NewCmdLogout returns the `auth logout` command.
func NewCmdLogout(f cmdutil.Factory, streams genericiooptions.IOStreams) *cobra.Command {
	o := &LogoutOptions{IOStreams: streams}

	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Clear this machine's cached credentials",
		Long: `Clear this machine's cached credentials.

An AK/SK buys a short-lived machine token, re-obtained from the key pair on
every run, so there is nothing to revoke on the platform. Logging out clears the
cached token; the credential itself lives in the console until the key is
deleted there.

--purge-key additionally deletes this machine's client key, so the next exchange
binds a new one — which is also what makes the console's binding list change.`,
		Example: `  # Clear the cached token
  harness auth logout

  # Also remove this machine's client key, forcing a fresh binding next time
  harness auth logout --purge-key`,
		Args:              cobra.NoArgs,
		DisableAutoGenTag: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return o.run(f)
		},
	}

	cmd.Flags().BoolVar(&o.PurgeKey, "purge-key", false,
		"Also delete this machine's client key, so the next sign-in binds a new one")
	return cmd
}

func (o *LogoutOptions) run(f cmdutil.Factory) error {
	session := f.Session()
	defer session.Close()

	// A configuration error does not stop the local cleanup: a user who set a
	// removed variable must still be able to clear what is on disk.
	mode := session.Cred.Mode()
	_ = session.Logout()

	switch mode {
	case auth.ModeMachine:
		fmt.Fprintln(o.Out, "✓ 已清除本机缓存的机器令牌")
		fmt.Fprintln(o.Out, "  注意：access key 仍然有效，它保存在控制台「密钥管理」里，需要在那里删除才会失效。")
	default:
		fmt.Fprintln(o.Out, "✓ 本机凭据已清除")
	}

	if o.PurgeKey {
		if err := auth.RemoveClientKey(""); err != nil {
			return fmt.Errorf("删除本机客户端密钥失败: %w", err)
		}
		fmt.Fprintln(o.Out, "✓ 已删除本机客户端密钥，下次登录会重新绑定一把新的。")
	}
	return nil
}
