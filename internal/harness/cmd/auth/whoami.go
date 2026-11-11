// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/onex"
)

// WhoamiOptions carries what `auth whoami` needs.
type WhoamiOptions struct {
	// Output selects table or json.
	Output string

	genericiooptions.IOStreams
}

// NewCmdWhoami returns the `auth whoami` command.
func NewCmdWhoami(f cmdutil.Factory, streams genericiooptions.IOStreams) *cobra.Command {
	o := &WhoamiOptions{Output: "table", IOStreams: streams}

	cmd := &cobra.Command{
		Use:   "whoami",
		Short: "Print the account the current credentials belong to",
		Long: `Print the account the current credentials belong to.

A session credential is asked of the platform, because iam is the only thing that
knows the account's roles and permissions and a client that read them out of a
token would be making an authorization decision the platform never delegated.

A machine credential is not: iam's account surface is closed to machines — the
whole of it, deliberately, because a shared key must not be able to act as the
account behind it. So the machine identity is reported from the token the CLI
holds, and a request to the platform is made only to prove the credential still
works.`,
		Example: `  harness auth whoami
  harness auth whoami -o json`,
		Args:              cobra.NoArgs,
		DisableAutoGenTag: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return o.run(cmd.Context(), f)
		},
	}

	cmd.Flags().StringVarP(&o.Output, "output", "o", o.Output, "Output format: table or json")
	return cmd
}

// Identity is what whoami reports, for both output formats.
type Identity struct {
	Mode       string   `json:"mode"`
	UserID     string   `json:"userId,omitempty"`
	Name       string   `json:"name,omitempty"`
	Roles      []string `json:"roles,omitempty"`
	AKSKID     string   `json:"akskId,omitempty"`
	Thumbprint string   `json:"thumbprint,omitempty"`
	ExpiresAt  string   `json:"expiresAt,omitempty"`
	Gateway    string   `json:"gateway,omitempty"`
}

func (o *WhoamiOptions) run(ctx context.Context, f cmdutil.Factory) error {
	session := f.Session()
	defer session.Close()

	cred, err := session.RequireCredential()
	if err != nil {
		return err
	}
	if session.Gateway == nil {
		return fmt.Errorf("未配置 OneX 网关地址：请设置 HARNESS_GATEWAY_ADDRESS 或 --gateway.address")
	}

	client, err := session.Client()
	if err != nil {
		return err
	}

	identity := Identity{Mode: string(cred.Mode()), Gateway: session.Gateway.Address()}

	// The machine identity is the only kind this CLI can hold. Its account
	// surface is closed to machines, so the token's claims are the identity and
	// /v1/usage is the liveness probe: the one route the platform opens to them.
	token, err := cred.Token(ctx)
	if err != nil {
		return describeAPIError(err)
	}
	if claims, err := auth.UnverifiedClaims(token.Access); err == nil {
		identity.UserID = claims.UserID
		identity.Name = claims.DisplayName()
		identity.Roles = claims.Roles
		identity.ExpiresAt = formatTime(token.ExpiresAt)
	}
	identity.AKSKID = token.AKSKID
	identity.Thumbprint = token.JKT

	if _, _, err := client.Usage(ctx, onex.MetricAgent); err != nil {
		if onex.IsMachineScope(err) {
			return fmt.Errorf("%w\n"+
				"该服务没有把这条路由开给机器身份：需要在它的 auth.machine-paths 里加上它", err)
		}
		if onex.IsUnauthenticated(err) {
			return fmt.Errorf("%w（凭据被平台拒绝，可能需要重新登录）", err)
		}
		return err
	}

	if o.Output == "json" {
		encoded, err := json.MarshalIndent(identity, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(o.Out, string(encoded))
		return nil
	}

	w := tabwriter.NewWriter(o.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "身份类型\t%s\n", kindLabel(cred.Mode()))
	fmt.Fprintf(w, "接入点\t%s\n", identity.Gateway)
	fmt.Fprintf(w, "用户 ID\t%s\n", orDash(identity.UserID))
	if identity.Name != "" {
		fmt.Fprintf(w, "名称\t%s\n", identity.Name)
	}
	if len(identity.Roles) > 0 {
		fmt.Fprintf(w, "角色\t%v\n", identity.Roles)
	}
	if identity.AKSKID != "" {
		fmt.Fprintf(w, "密钥\t%s（本机绑定 %s）\n", auth.MaskKey(identity.AKSKID), auth.MaskThumbprint(identity.Thumbprint))
	}
	if identity.ExpiresAt != "" {
		fmt.Fprintf(w, "令牌有效期\t%s\n", identity.ExpiresAt)
	}
	return w.Flush()
}

// describeAPIError adds the one instruction a 401 is missing.
func describeAPIError(err error) error {
	if onex.IsUnauthenticated(err) {
		return fmt.Errorf("%w\n该凭据已被平台拒绝，请重新运行 `harness auth login`", err)
	}
	if onex.IsDeviceLimitReached(err) {
		return fmt.Errorf("%w\n设备数由会员档位决定：请在控制台删除多余密钥或升级会员", err)
	}
	return err
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format(time.RFC3339)
}
