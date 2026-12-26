// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package agent

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/onex"
)

// AskOptions carries what `agent ask` needs.
type AskOptions struct {
	// File reads the question from a file instead of the argument, for a prompt
	// too long to type and too long to keep in a shell's history.
	File string

	// question is the text, from either source, resolved before anything is sent.
	question string

	genericiooptions.IOStreams
}

// NewCmdAsk returns the `agent ask` command.
func NewCmdAsk(f cmdutil.Factory, streams genericiooptions.IOStreams) *cobra.Command {
	o := &AskOptions{IOStreams: streams}

	cmd := &cobra.Command{
		Use:   "ask QUESTION",
		Short: "Ask one question and stream the answer",
		Long: `Ask one question and stream the answer.

The command opens a session, sends the question, prints the answer as it arrives,
and closes the stream when the run ends. The session is left behind: it belongs to
the account, and the console can read it.

# A run that pauses is stopped, and this is deliberate

The assistant can pause a run to ask something — to have a tool call approved, or
to ask a clarifying question of its own. Answering either is a conversation this
command does not have: it prints the pause and cancels the run rather than
waiting for a person who may not be there. That is the conservative direction, and
the run is charged either way.

# Ctrl-C stops the rendering, not the run

Cancelling the command ends the stream on this side. The run continues upstream
and its answer is written to the session, unless it is stopped — which is why the
pause path calls stop explicitly rather than relying on the disconnect.`,
		Example: `  harness agent ask "这门课的第三章讲了什么"
  harness agent ask --file question.md`,
		Args:              cobra.MaximumNArgs(1),
		DisableAutoGenTag: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.complete(args); err != nil {
				return err
			}
			return o.run(cmd.Context(), f)
		},
	}

	cmd.Flags().StringVarP(&o.File, "file", "f", "", "Read the question from this file instead of the argument")
	return cmd
}

func (o *AskOptions) complete(args []string) error {
	switch {
	case o.File != "" && len(args) > 0:
		return fmt.Errorf("--file 与直接给出问题只能二选一")
	case o.File != "":
		raw, err := os.ReadFile(o.File)
		if err != nil {
			return fmt.Errorf("读取问题文件失败: %w", err)
		}
		o.question = strings.TrimSpace(string(raw))
	case len(args) == 1:
		o.question = args[0]
	}

	// harness:ignore code-quality-r04: blank CLI question is rejected at the boundary
	if strings.TrimSpace(o.question) == "" {
		return fmt.Errorf("需要一个问题：`harness agent ask \"…\"`，或用 --file 给出")
	}
	return nil
}

func (o *AskOptions) run(ctx context.Context, f cmdutil.Factory) error {
	session := f.Session()
	// The gateway has a default address, so a successful Client() alone does not
	// prove a credential was configured. RequireCredential reports a rejected
	// configuration — the gateway address, a half-supplied key pair — before it
	// reports "not logged in", so the message names the thing to fix instead of
	// asking for credentials that were already passed.
	if _, err := session.RequireCredential(); err != nil {
		return err
	}
	client, err := session.Client()
	if err != nil {
		return describeFailure(err)
	}

	sessionID, err := client.CreateSession(ctx)
	if err != nil {
		return describeFailure(err)
	}

	runID, stopped, err := o.stream(ctx, client, sessionID)
	if err != nil {
		return err
	}

	// A run this command walked away from is stopped explicitly: a disconnect
	// ends the rendering, not the work, and leaving it running would spend the
	// account's allowance on an answer nobody will read.
	if stopped && runID != "" {
		if err := client.StopRun(ctx, runID); err != nil {
			fmt.Fprintf(o.ErrOut, "警告：运行已在本地中止，但停止请求失败：%v\n", err)
			fmt.Fprintf(o.ErrOut, "  它可能仍在平台上运行并计费；会话 ID：%s\n", sessionID)
		} else {
			fmt.Fprintf(o.ErrOut, "（已停止运行 %s）\n", runID)
		}
	}
	return nil
}

// stream renders the run, and reports whether it ended with a run left to stop.
func (o *AskOptions) stream(ctx context.Context, client *onex.Client, sessionID string) (runID string, abandoned bool, err error) {
	// The answer is written without a trailing newline of its own, so the shell
	// prompt lands on the same line as the last fragment. One is added at the end,
	// once, when there is something to end.
	wrote := false

	onEvent := func(e onex.Event) error {
		if e.RunID != "" {
			runID = e.RunID
		}
		switch e.Type {
		case onex.EventDelta:
			// Reasoning is shown dimmed and labelled, because a reader who cannot
			// tell it from the answer will think the model is confused.
			if e.Reasoning {
				fmt.Fprintf(o.ErrOut, "%s", e.Text)
				return nil
			}
			fmt.Fprintf(o.Out, "%s", e.Text)
			wrote = true

		case onex.EventFinal:
			// The final carries the whole answer, which was already streamed
			// fragment by fragment. Printing it would double the text, so it is
			// used only for the cases where nothing was streamed.
			if !wrote && e.Text != "" {
				fmt.Fprint(o.Out, e.Text)
				wrote = true
			}
			if e.Stopped {
				fmt.Fprintln(o.ErrOut)
				fmt.Fprintln(o.ErrOut, "（运行被停止，以上是已产生的部分）")
			}

		case onex.EventError:
			return fmt.Errorf("运行失败：%s", e.Error)

		case onex.EventInterrupt:
			o.reportInterrupt(e)
			abandoned = true
			return errStopHere
		}
		return nil
	}

	err = client.SendMessage(ctx, sessionID, o.question, onEvent)
	if wrote {
		fmt.Fprintln(o.Out)
	}
	if err != nil && err != errStopHere {
		return runID, abandoned, describeFailure(err)
	}
	return runID, abandoned, nil
}

// errStopHere unwinds the stream from inside the callback. It never leaves this
// file: the caller checks for it and reports the pause instead.
var errStopHere = fmt.Errorf("stream stopped by the caller")

// reportInterrupt says what the run is waiting for, and that this command is not
// going to provide it.
func (o *AskOptions) reportInterrupt(e onex.Event) {
	fmt.Fprintln(o.ErrOut)
	fmt.Fprintln(o.ErrOut)
	switch {
	case e.Interrupt == nil:
		fmt.Fprintln(o.ErrOut, "运行暂停，等待一个决定。")
	case e.Interrupt.Kind == "question":
		fmt.Fprintf(o.ErrOut, "助手反问：%s\n", e.Interrupt.Question)
		fmt.Fprintln(o.ErrOut, "命令行这一版不回答反问，已取消该运行。")
	default:
		fmt.Fprintf(o.ErrOut, "运行请求批准工具 %q，命令行这一版不代为批准，已取消该运行。\n", e.Interrupt.Tool)
	}
}

// describeFailure turns the platform's refusals into something actionable.
//
// The two that matter here are the membership gate and the machine scope: both
// are deployment or subscription facts that a bare "forbidden" hides.
func describeFailure(err error) error {
	switch {
	case onex.IsMachineScope(err):
		return fmt.Errorf("%w\n"+
			"该服务没有把这条路由开给机器身份：需要在它的 auth.machine-paths 里加上它", err)
	case onex.IsMembershipRequired(err):
		return fmt.Errorf("%w\n"+
			"AK/SK 与助手都是会员能力：该密钥的 owner 需要是 Pro / Max / Team 会员", err)
	case onex.IsDeviceLimitReached(err):
		return fmt.Errorf("%w\n"+
			"设备数由会员档位决定：请在控制台「账号 → 密钥管理」删除多余密钥，或升级会员", err)
	case onex.IsQuotaExhausted(err):
		return fmt.Errorf("%w\n"+
			"用 `harness auth status` 看还剩多少额度", err)
	case onex.IsUnauthenticated(err):
		return fmt.Errorf("%w\n"+
			"凭据被平台拒绝，请重新运行 `harness auth login`", err)
	default:
		return err
	}
}
