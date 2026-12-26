// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package util

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	"code.feizaonet.com/ai/harness/internal/harness/onex"
)

const (
	// AnnotationNoQuota exempts a leaf command from the platform allowance.
	// It is for commands that are purely local and deterministic — running them
	// must not require a gateway or a credential. `convention check` is the
	// only current user: it parses Go files with no model call.
	AnnotationNoQuota = "harness.io/no-quota"

	// consumeTimeout bounds the platform call that admits a command. Short
	// enough that an unreachable gateway is a refusal, not a hang; long enough
	// to cover a token exchange on a cold cache.
	consumeTimeout = 15 * time.Second

	// warnThreshold is where "almost out" replaces silence. The exact free-tier
	// limit is a server-side setting, so this is a practical "almost out"
	// threshold rather than a fraction of one particular plan.
	warnThreshold = 20

	// credentialHint points at the console and the config file rather than the
	// flag on purpose: opts.Complete() unmarshals the file over the values the
	// flags wrote, so --user.access-key is silently ignored on a machine whose
	// yaml has a user block. The file is the only place a reader can be sure
	// took effect. `harness auth login` is not named because it is not registered
	// in this build (see cmd.go).
	credentialHint = "请在控制台「密钥管理」创建密钥，并写入 ~/.harness/harness.yaml 的 " +
		"user.access-key / user.secret-key"
)

// GatePreRunE returns the PersistentPreRunE that admits a command group only
// when the platform records the call.
//
// # What it gates
//
// One unit per leaf execution: the command actually running, not the parents a
// user types before it. `--help` never reaches here (cobra answers it before any
// hook), and a parent invoked without a subcommand shows help through the same
// check — see the HasSubCommands test.
//
// # Who gets through
//
// Any account on a known tier. The free tier is not a refusal: the platform
// seeds it with 200 agent calls that never reset, and the CLI spends from that
// same ledger. What refuses a free user is running out of those calls, which the
// platform answers with a 429 — not this gate.
//
// # Why the count is on the platform
//
// A local counter can be reset by deleting ~/.harness/harness.db, and a container
// whose HOME is an emptyDir resets it on restart, so it could only ever be a
// suggestion. The platform's ledger row is the one a user cannot edit; the client
// asks before it does the work, and runs only if the answer is yes.
//
// # Why it fails closed
//
// An unreachable gateway, a 5xx, a rejected credential and an exhausted
// allowance are all refusals. The alternative — running when the count could not
// be taken — is exactly the bypass this gate exists to prevent.
func GatePreRunE(owner *cobra.Command, f Factory) func(*cobra.Command, []string) error {
	return func(c *cobra.Command, args []string) error {
		if err := chainAncestorPreRun(owner, c, args); err != nil {
			return err
		}

		if c.HasSubCommands() {
			return nil
		}

		if c.Annotations[AnnotationNoQuota] == "true" {
			return nil
		}

		return RequireQuota(c.Context(), f, c.CommandPath(), c.ErrOrStderr())
	}
}

// chainAncestorPreRun runs the nearest ancestor's PersistentPreRunE.
//
// # Why it is called by hand
//
// cobra stops at the first PersistentPreRunE it finds (EnableTraverseRunHooks is
// off by default), so setting one on a parent silently replaces the root's —
// which is where opts.Complete() loads AK/SK from the config file and the
// environment. Without it the credential checked below would be whatever was
// parsed from flags alone.
//
// The same cobra rule means a hook added *below* these parents would stop the
// gate from running at all; keep that in mind when adding one.
func chainAncestorPreRun(owner, c *cobra.Command, args []string) error {
	for p := owner.Parent(); p != nil; p = p.Parent() {
		if p.PersistentPreRunE != nil {
			return p.PersistentPreRunE(c, args)
		}
	}
	return nil
}

// RequireQuota asks the platform to record one call of command and reports
// whether the command may proceed.
//
// A nil factory allows the command: it is how the command packages' own tests
// build them, and a production run always passes the root factory.
func RequireQuota(ctx context.Context, f Factory, command string, warn io.Writer) error {
	if f == nil {
		return nil
	}
	// cobra only attaches a context once a command has been executed, so a hook
	// invoked directly (a test, or a caller that builds its own tree) can arrive
	// with none. WithTimeout panics on a nil parent, and there is no ancestor to
	// inherit from in that case.
	if ctx == nil {
		ctx = context.Background() //nolint:contextcheck // no parent exists to inherit from
	}

	session := f.Session()

	// Configuration is checked before the network so the common mistake — no key
	// pair at all — is answered without waiting for a gateway to say 401.
	if _, err := session.RequireCredential(); err != nil {
		// ErrLoginRequired already names the console and the config keys;
		// appending the same sentence twice would read as two problems.
		if errors.Is(err, auth.ErrLoginRequired) {
			return err
		}
		return fmt.Errorf("%w\n%s", err, credentialHint)
	}

	client, err := session.Client()
	if err != nil {
		return err
	}

	consumeCtx, cancel := context.WithTimeout(ctx, consumeTimeout)
	defer cancel()

	summary, err := client.Consume(consumeCtx, onex.MetricAgent, 1, command)
	if err != nil {
		return describeConsumeFailure(err, command)
	}

	if warn != nil && summary.Limit > 0 && summary.Remaining <= warnThreshold {
		fmt.Fprintf(warn, "提示：AI 调用额度仅剩 %d 次（%d/%d）\n",
			summary.Remaining, summary.Used, summary.Limit)
	}
	return nil
}

// describeConsumeFailure turns the platform's refusal into the one sentence the
// reader can act on, without hiding the original error.
func describeConsumeFailure(err error, command string) error {
	switch {
	case onex.IsQuotaExhausted(err):
		// The free tier's allowance is cumulative and never resets; a paid
		// membership is uncapped. The exact number is a server-side setting, so
		// it is deliberately not repeated here — it has already drifted once.
		return fmt.Errorf("AI 调用额度已用尽（免费版累计、不重置；会员不限次数），"+
			"已拒绝执行：%s\n可在控制台开通会员后重试", command)
	case onex.IsMembershipRequired(err):
		return fmt.Errorf("平台拒绝：该账号当前档位不支持此操作：%w\n%s", err, credentialHint)
	case onex.IsDeviceLimitReached(err):
		return fmt.Errorf("该账号的设备（访问密钥）数量已达上限，已拒绝执行：%w\n"+
			"请到控制台「密钥管理」删除不再使用的密钥，或升级档位", err)
	case onex.IsMachineScope(err):
		return fmt.Errorf("平台未向机器凭据开放该路由，已拒绝执行：%w\n"+
			"这是部署配置问题（ox-agent-apiserver 的 auth.machine-paths），请联系平台运维", err)
	case errors.Is(err, auth.ErrAKSKRejected):
		// The sentinel already says what is wrong with the key; wrapping it in
		// "凭据被平台拒绝…拒绝执行" ("credentials rejected by the platform… execution
		// rejected") would say "rejected" three times and bury the remedy. The
		// request prefix is dropped for the same reason.
		return fmt.Errorf("%w\n已拒绝执行\n%s", auth.ErrAKSKRejected, credentialHint)
	case errors.Is(err, auth.ErrProofRejected):
		// The key is fine here — it is the clock — so the "create a key" hint
		// would send the reader to a second key that fails identically.
		return fmt.Errorf("%w\n已拒绝执行", auth.ErrProofRejected)
	case errors.Is(err, auth.ErrLoginRequired):
		// Already names the console and the config keys; the hint would repeat it.
		return err
	case onex.IsUnauthenticated(err):
		return fmt.Errorf("凭据被平台拒绝，已拒绝执行：%w\n%s", err, credentialHint)
	default:
		return fmt.Errorf("无法向平台记账，已拒绝执行（fail-closed）：%w", err)
	}
}
