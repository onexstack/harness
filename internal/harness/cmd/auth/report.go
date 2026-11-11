// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/onex"
)

// reportToken prints what was established.
func reportToken(out io.Writer, session *cmdutil.Session, token auth.Token) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)

	// The exchange response carries the key identifier but not the account, so
	// the account comes out of the token this process just received. It is
	// decoded without verification and used only to print — see auth.Claims.
	claims, _ := auth.UnverifiedClaims(token.Access)

	fmt.Fprintln(w, "✓ 已通过 AK/SK 登录（机器身份，本机持有私钥）")
	fmt.Fprintf(w, "  账号\t%s\n", orDash(claims.DisplayName()))
	fmt.Fprintf(w, "  接入点\t%s\n", orDash(session.Gateway.Address()))
	fmt.Fprintf(w, "  密钥\t%s（本机绑定 %s）\n", auth.MaskKey(token.AKSKID), auth.MaskThumbprint(token.JKT))
	fmt.Fprintf(w, "  令牌\t%s 后自动续换\n", humanDuration(timeUntil(token.ExpiresAt)))

	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(out)
	fmt.Fprintln(out, "提示：同一把 access key 在一台机器上绑定时，会把此前绑定的那台顶掉。")
	fmt.Fprintln(out, "     多台机器请各用一把密钥（设备数由会员档位决定）。")
	// Best effort: the login itself has already succeeded, and a device line
	// that could not be read must not turn a successful sign-in into an error.
	reportDevices(out, session, false)
	return nil
}

// reportUsage prints the quota position, if it can be read.
//
// A failure is reported on one line and not returned: `auth status` is a
// reporting command, and a machine that is offline is exactly when a user runs it
// to find out what they have.
func reportUsage(out io.Writer, session *cmdutil.Session, quiet bool) {
	client, err := session.Client()
	if err != nil {
		if !quiet {
			fmt.Fprintf(out, "  配额\t（未配置网关，无法读取）\n")
		}
		return
	}

	ctx, cancel := contextWithTimeout()
	defer cancel()

	summary, granted, err := client.Usage(ctx, "agent")
	if err != nil {
		if !quiet {
			// The quota read exchanges a machine token, so on a machine beyond
			// the tier's device set it is the device cap that answers, not a
			// bad network. Say which — "读取失败" ("read failed") would send the reader looking
			// at their network while the fix is in the console.
			if onex.IsDeviceLimitReached(err) {
				fmt.Fprintf(out, "  配额\t（本机未被当前档位覆盖：%s）\n", oneLine(err.Error()))
			} else {
				fmt.Fprintf(out, "  配额\t读取失败：%s\n", oneLine(err.Error()))
			}
		}
		return
	}
	if !granted {
		if !quiet {
			fmt.Fprintf(out, "  配额\t当前档位不含 agent 额度\n")
		}
		return
	}

	switch {
	case summary.IsUnlimited():
		fmt.Fprintf(out, "  配额\tagent 已用 %d，不限量\n", summary.Used)
	case summary.Exhausted():
		fmt.Fprintf(out, "  配额\tagent %d/%d —— 已用尽，需要升级档位\n", summary.Used, summary.Limit)
	default:
		fmt.Fprintf(out, "  配额\tagent %d/%d，剩余 %d\n", summary.Used, summary.Limit, summary.Remaining)
	}
}

// reportDevices writes the access-key position, if it can be read.
//
// Best effort for reportUsage's reason, and one more: the list endpoint is open
// to any authenticated caller precisely so an over-limit machine can still see
// its own count and revoke a key. A device line that cannot be read is omitted,
// not reported as a failure.
func reportDevices(out io.Writer, session *cmdutil.Session, quiet bool) {
	if quiet {
		return
	}
	client, err := session.Client()
	if err != nil {
		return
	}

	ctx, cancel := contextWithTimeout()
	defer cancel()

	devices, err := client.AKSKDevices(ctx)
	if err != nil || devices.DeviceLimit <= 0 {
		return
	}
	fmt.Fprintf(out, "  设备\t%d/%d（access key）\n", devices.Used, devices.DeviceLimit)
}

// contextWithTimeout bounds the one network call a reporting command makes.
//
// Short, and deliberately shorter than the credential timeout: a status command
// that hangs for thirty seconds is worse than one that says the quota could not
// be read, because everything else it reports came from local state.
func contextWithTimeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

// humanDuration renders a duration the way a person reading a status line wants
// it: two units at most, and "已过期" ("expired") rather than a negative number.
func humanDuration(d time.Duration) string {
	if d <= 0 {
		return "已过期"
	}
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d 分 %d 秒", int(d.Minutes()), int(d.Seconds())%60)
	default:
		return fmt.Sprintf("%d 小时 %d 分", int(d.Hours()), int(d.Minutes())%60)
	}
}

func timeUntil(t time.Time) time.Duration {
	if t.IsZero() {
		return 0
	}
	return time.Until(t)
}

// oneLine keeps a multi-line error from breaking a table row.
func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func orDash(s string) string {
	if s == "" {
		return "（未知）"
	}
	return s
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
