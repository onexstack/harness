// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package feishu implements the `harness feishu` CLI: it registers a new
// Feishu/Lark bot via QR onboarding (device-code flow) or validates and binds
// existing app credentials, then prints the resolved app_id/app_secret for the
// server configuration (configs/oai-chat-apiserver.dev.yaml).
package feishu

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

const (
	modeAuto = "auto"
	modeNew  = "new"
	modeBind = "bind"
)

// NewCmdFeishu returns the `harness feishu` command group.
func NewCmdFeishu(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "feishu",
		Short: "Register or bind a Feishu/Lark bot application",
		Long:  "Register a new Feishu/Lark bot via QR onboarding, or bind existing app credentials, and print the resolved app_id/app_secret for the server config.",
	}
	cmd.AddCommand(newCmdSetup(ioStreams))
	cmd.AddCommand(newCmdNew(ioStreams))
	cmd.AddCommand(newCmdBind(ioStreams))
	return cmd
}

// setupOptions holds the shared flags for the feishu subcommands.
type setupOptions struct {
	app          string
	appID        string
	appSecret    string
	platformType string
	timeout      int

	ioStreams genericiooptions.IOStreams
}

func (o *setupOptions) addFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&o.app, "app", "", "existing credentials in app_id:app_secret format")
	cmd.Flags().StringVar(&o.appID, "app-id", "", "existing app_id")
	cmd.Flags().StringVar(&o.appSecret, "app-secret", "", "existing app_secret")
	cmd.Flags().StringVar(&o.platformType, "platform-type", "", "force platform type: feishu or lark")
	cmd.Flags().IntVar(&o.timeout, "timeout", 600, "QR onboarding timeout in seconds")
}

func newCmdSetup(ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &setupOptions{ioStreams: ioStreams}
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Register (new) or bind an existing bot, auto-detected by flags",
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.run(cmd, modeAuto))
		},
	}
	o.addFlags(cmd)
	return cmd
}

func newCmdNew(ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &setupOptions{ioStreams: ioStreams}
	cmd := &cobra.Command{
		Use:   "new",
		Short: "Register a new bot via QR onboarding",
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.run(cmd, modeNew))
		},
	}
	o.addFlags(cmd)
	return cmd
}

func newCmdBind(ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &setupOptions{ioStreams: ioStreams}
	cmd := &cobra.Command{
		Use:   "bind",
		Short: "Validate and bind existing app credentials",
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.run(cmd, modeBind))
		},
	}
	o.addFlags(cmd)
	return cmd
}

func (o *setupOptions) run(cmd *cobra.Command, mode string) error {
	appID, appSecret, err := resolveInputs(mode, o.app, o.appID, o.appSecret)
	if err != nil {
		return err
	}

	platformType, err := normalizePlatformType(o.platformType)
	if err != nil {
		return err
	}

	switch mode {
	case modeNew:
		if appID != "" || appSecret != "" {
			return fmt.Errorf("new mode does not accept credentials; use `harness feishu bind`")
		}
		fmt.Fprintln(o.ioStreams.Out, "请使用飞书/Lark 手机 App 扫描下方链接完成机器人创建与授权：")
		result, err := runRegistrationFlow(o.timeout, func(url string) {
			fmt.Fprintf(o.ioStreams.Out, "URL: %s\n\n", url)
		})
		if err != nil {
			return fmt.Errorf("onboarding failed: %w", err)
		}
		appID, appSecret = result.AppID, result.AppSecret
		if platformType == "" {
			platformType = result.Platform
		}

	case modeBind:
		detected, err := validateAppCredentials(appID, appSecret, platformType)
		if err != nil {
			return fmt.Errorf("app_id/app_secret validation failed: %w", err)
		}
		if platformType == "" {
			platformType = detected
		}
		fmt.Fprintf(o.ioStreams.Out, "Credentials verified for app_id %s.\n", appID)

	case modeAuto:
		if appID != "" && appSecret != "" {
			return o.run(cmd, modeBind)
		}
		return o.run(cmd, modeNew)
	}

	if platformType == "" {
		platformType = "feishu"
	}

	fmt.Fprintf(o.ioStreams.Out, "\n✅ Feishu/Lark bot configured\n")
	fmt.Fprintf(o.ioStreams.Out, "   Platform: %s\n", platformType)
	fmt.Fprintf(o.ioStreams.Out, "   App ID:   %s\n", appID)
	fmt.Fprintf(o.ioStreams.Out, "   App Secret: %s\n", appSecret)
	fmt.Fprintln(o.ioStreams.Out, "\n请将以上凭证填入 configs/oai-chat-apiserver.dev.yaml 的 lark 配置段：")
	fmt.Fprintf(o.ioStreams.Out, "   lark:\n     app-id: %s\n     app-secret: %s\n", appID, appSecret)
	return nil
}

// resolveInputs resolves the effective mode and credentials from the flags.
func resolveInputs(mode, app, appID, appSecret string) (string, string, error) {
	app = strings.TrimSpace(app)
	appID = strings.TrimSpace(appID)
	appSecret = strings.TrimSpace(appSecret)

	if app != "" && (appID != "" || appSecret != "") {
		return "", "", fmt.Errorf("use either --app or --app-id/--app-secret, not both")
	}
	if app != "" {
		var err error
		appID, appSecret, err = parseAppPair(app)
		if err != nil {
			return "", "", err
		}
	}
	if appID != "" || appSecret != "" {
		if appID == "" || appSecret == "" {
			return "", "", fmt.Errorf("both --app-id and --app-secret are required")
		}
	}
	if mode == modeBind && (appID == "" || appSecret == "") {
		return "", "", fmt.Errorf("bind mode requires credentials: use --app id:secret or --app-id/--app-secret")
	}
	return appID, appSecret, nil
}

func normalizePlatformType(raw string) (string, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return "", nil
	}
	if raw != "feishu" && raw != "lark" {
		return "", fmt.Errorf("invalid --platform-type %q, want feishu or lark", raw)
	}
	return raw, nil
}
