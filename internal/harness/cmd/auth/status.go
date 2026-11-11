// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"fmt"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

// StatusOptions carries what `auth status` needs.
type StatusOptions struct {
	// Offline skips the one network call, for a script that wants the local
	// answer and must not wait.
	Offline bool

	genericiooptions.IOStreams
}

// NewCmdStatus returns the `auth status` command.
func NewCmdStatus(f cmdutil.Factory, streams genericiooptions.IOStreams) *cobra.Command {
	o := &StatusOptions{IOStreams: streams}

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Report which credential is configured and how much allowance is left",
		Long: `Report which credential is configured and how much allowance is left.

Everything except the quota line comes from local state, so this works with the
platform unreachable — which is exactly when a user runs it. The quota line is a
best-effort read of the same ledger the platform's own run-time gate consults, so
the number here and the number that stops a run cannot disagree.

The machine kind also prints the client key's thumbprint. After a key is bound on
a second machine, the first is displaced; the console shows which thumbprint is
currently bound, and this is the other half of that comparison.`,
		Example: `  harness auth status
  harness auth status --offline   # skip the quota read`,
		Args:              cobra.NoArgs,
		DisableAutoGenTag: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return o.run(f)
		},
	}

	cmd.Flags().BoolVar(&o.Offline, "offline", false, "Do not read usage from the platform")
	return cmd
}

func (o *StatusOptions) run(f cmdutil.Factory) error {
	session := f.Session()
	defer session.Close()

	w := tabwriter.NewWriter(o.Out, 0, 0, 2, ' ', 0)

	// A configuration that was rejected is reported before "nothing configured".
	//
	// Both leave Gateway nil — an address that failed to parse never becomes one —
	// so testing the field first told somebody who had set the address that they
	// had not. The recorded cause is the more specific fact and has to win.
	if session.CredErr != nil {
		if session.Gateway != nil {
			fmt.Fprintf(w, "接入点\t%s\n", session.Gateway.Address())
		} else {
			fmt.Fprintln(w, "接入点\t（配置有误）")
		}
		fmt.Fprintf(w, "身份\t配置有误：%s\n", oneLine(session.CredErr.Error()))
		_ = w.Flush()
		return nil
	}

	if session.Gateway == nil {
		fmt.Fprintln(w, "接入点\t（未配置）")
		fmt.Fprintln(w, "身份\t匿名——只有不访问 OneX 的本地命令可用")
		_ = w.Flush()
		fmt.Fprintf(o.Out, "\n设置 HARNESS_GATEWAY_ADDRESS 或 --gateway.address 后即可登录。\n")
		return nil
	}

	fmt.Fprintf(w, "接入点\t%s\n", session.Gateway.Address())

	cred := session.Cred
	switch cred.Mode() {
	case auth.ModeAnonymous:
		fmt.Fprintln(w, "身份\t匿名——未配置凭据")
		_ = w.Flush()
		fmt.Fprintf(o.Out, "\n%s\n", auth.ErrLoginRequired)
		return nil

	case auth.ModeMachine:
		cached, ok := o.localToken(session)
		if !ok {
			fmt.Fprintln(w, "身份\t已配置凭据，本机暂未缓存令牌（首次调用时换取）")
		} else {
			claims, _ := auth.UnverifiedClaims(cached.Access)
			fmt.Fprintf(w, "身份\t%s（%s）\n", orDash(firstNonEmpty(cached.Name, claims.DisplayName())), kindLabel(cred.Mode()))
			fmt.Fprintf(w, "令牌\t%s\n", humanDuration(timeUntil(cached.ExpiresAt)))
			if cached.AKSKID != "" {
				fmt.Fprintf(w, "密钥\t%s（本机绑定 %s）\n", auth.MaskKey(cached.AKSKID), auth.MaskThumbprint(cached.JKT))
			}
		}
		_ = w.Flush()
		o.reportQuota(session)

	default:
		fmt.Fprintf(w, "身份\t%s\n", cred.Mode())
		_ = w.Flush()
	}
	return nil
}

// localToken reads this machine's cached credential without obtaining one.
//
// A status command that went and exchanged a token would be a status command
// with a side effect, and it would spend the exchange endpoint's ceiling on a
// question about state rather than on work.
func (o *StatusOptions) localToken(session *cmdutil.Session) (cachedToken, bool) {
	if session.Store == nil || session.Gateway == nil {
		return cachedToken{}, false
	}

	row, err := session.Store.GetToken(auth.MachineRealm(session.Gateway))
	if err != nil || row == nil || row.Token == "" {
		return cachedToken{}, false
	}
	return cachedToken{
		Access:    row.Token,
		Name:      row.Name,
		AKSKID:    row.AKSKID,
		JKT:       row.JKT,
		ExpiresAt: time.Unix(row.ExpiresAt, 0),
	}, true
}

// reportQuota writes the usage line.
//
// It is printed by the quota reader rather than through the tabwriter above,
// because the reader may be slow — it is a network call — and a table that is
// flushed in two halves is a table a reader sees rearrange itself.
func (o *StatusOptions) reportQuota(session *cmdutil.Session) {
	fmt.Fprintln(o.Out)
	if o.Offline {
		fmt.Fprintln(o.Out, "配额\t（已跳过：--offline）")
		return
	}
	reportUsage(o.Out, session, false)
	reportDevices(o.Out, session, false)
}

// cachedToken is the part of a stored row a status line needs.
type cachedToken struct {
	Access    string
	Name      string
	AKSKID    string
	JKT       string
	ExpiresAt time.Time
}

func kindLabel(mode auth.Mode) string {
	if mode == auth.ModeMachine {
		return "AK/SK 机器身份"
	}
	return string(mode)
}
