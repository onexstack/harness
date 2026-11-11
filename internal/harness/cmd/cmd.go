// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

// Package cmd create a root cobra command and add subcommands to it.
package cmd

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/onexstack/onexstack/pkg/core"
	onexversion "github.com/onexstack/onexstack/pkg/version"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/cli-runtime/pkg/genericiooptions"
	"k8s.io/client-go/rest"
	cliflag "k8s.io/component-base/cli/flag"
	"k8s.io/component-base/logs"
	"k8s.io/klog/v2"
	genericcmd "k8s.io/kubectl/pkg/cmd"
	"k8s.io/kubectl/pkg/cmd/plugin"
	"k8s.io/kubectl/pkg/util/i18n"
	"k8s.io/kubectl/pkg/util/term"

	_ "code.feizaonet.com/ai/harness/internal/harness/cmd/ai"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/assetkeyd"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/cleanupzombies"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/completion"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/compose"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/convention"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/create"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/ide"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/mcp"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/options"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/sysload"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/upgrade"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/cmd/version"
	"code.feizaonet.com/ai/harness/internal/harness/helper"
	"code.feizaonet.com/ai/harness/internal/harness/securemem"
	clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"
)

const (
	harnessCmdHeaders = "HARNESS_COMMAND_HEADERS"
	defaultConfigName = "harness.yaml"
	defaultHomeDir    = ".harness"
	// currentModule is what the debug-info version fallback matches against.
	currentModule = "code.feizaonet.com/ai/harness"
)

type HarnessOptions struct {
	PluginHandler genericcmd.PluginHandler
	Arguments     []string
	// ConfigFlags   *genericiooptions.ConfigFlags

	genericiooptions.IOStreams
}

// NewDefaultHarnessCommand creates the `harness` command with default arguments.
func NewDefaultHarnessCommand() *cobra.Command {
	ioStreams := genericiooptions.IOStreams{In: os.Stdin, Out: os.Stdout, ErrOut: os.Stderr}
	return NewDefaultHarnessCommandWithArgs(HarnessOptions{
		PluginHandler: genericcmd.NewDefaultPluginHandler([]string{"harness"}),
		Arguments:     os.Args,
		IOStreams:     ioStreams,
	})
}

// NewDefaultHarnessCommandWithArgs creates the `harness` command with arguments.
func NewDefaultHarnessCommandWithArgs(o HarnessOptions) *cobra.Command {
	cmd := NewHarnessCommand(o)

	if o.PluginHandler == nil {
		return cmd
	}

	if len(o.Arguments) > 1 {
		cmdPathPieces := o.Arguments[1:]

		// only look for suitable extension executables if
		// the specified command does not already exist
		if foundCmd, foundArgs, err := cmd.Find(cmdPathPieces); err != nil {
			// Also check the commands that will be added by Cobra.
			// These commands are only added once rootCmd.Execute() is called, so we
			// need to check them explicitly here.
			var cmdName string // first "non-flag" arguments
			for _, arg := range cmdPathPieces {
				if !strings.HasPrefix(arg, "-") {
					cmdName = arg
					break
				}
			}

			switch cmdName {
			case "help", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
				// Don't search for a plugin
			default:
				if err := genericcmd.HandlePluginCommand(o.PluginHandler, cmdPathPieces, 1); err != nil {
					fmt.Fprintf(o.IOStreams.ErrOut, "Error: %v\n", err)
					os.Exit(1)
				}
			}
		} else {
			if !cmdutil.CmdPluginAsSubcommand.IsDisabled() {
				// Command exists(e.g. kubectl create), but it is not certain that
				// subcommand also exists (e.g. kubectl create networkpolicy)
				// we also have to eliminate kubectl create -f
				if genericcmd.IsSubcommandPluginAllowed(foundCmd.Name()) && len(foundArgs) >= 1 && !strings.HasPrefix(foundArgs[0], "-") {
					subcommand := foundArgs[0]
					builtinSubcmdExist := false
					for _, subcmd := range foundCmd.Commands() {
						if subcmd.Name() == subcommand {
							builtinSubcmdExist = true
							break
						}
					}

					if !builtinSubcmdExist {
						if err := genericcmd.HandlePluginCommand(o.PluginHandler, cmdPathPieces, len(cmdPathPieces)-len(foundArgs)+1); err != nil {
							fmt.Fprintf(o.IOStreams.ErrOut, "Error: %v\n", err)
							os.Exit(1)
						}
					}
				}
			}
		}
	}

	return cmd
}

// NewHarnessCommand creates the `harness` command and its nested children.
func NewHarnessCommand(o HarnessOptions) *cobra.Command {
	warningHandler := rest.NewWarningWriter(o.IOStreams.ErrOut, rest.WarningWriterOptions{Deduplicate: true, Color: term.AllowsColorOutput(o.IOStreams.ErrOut)})
	warningsAsErrors := false
	printVersion := false
	opts := clioptions.NewOptions()
	// Parent command to which all subcommands are added.
	cmds := &cobra.Command{
		Use:   "harness",
		Short: i18n.T("harness is a command-line tool for the onex technology stack scaffold"),
		Long: templates.LongDesc(`
			harness is a command-line tool for the onex technology stack scaffold..

			Find more information at:
				https://code.feizaonet.com/ai/harness`),
		Run:               runHelp,
		DisableAutoGenTag: true,
		// Hook before and after Run initialize and write profiles to disk,
		// respectively.
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Defense in depth: main already called Boot, but a subcommand can
			// override this hook, so every command that reaches cobra checks
			// again before doing any asset work.
			if err := securemem.AssertNotDebugged(); err != nil {
				return err
			}

			// --version is hidden from the flag list but still the shortest way
			// for a script to ask. The build's static version is empty outside a
			// release, so the debug-info fallback is what makes this print
			// anything at all — the same pair `harness version` uses.
			if printVersion {
				info := onexversion.Get()
				if info.GitVersion == "" {
					info = onexversion.GetFromDebugInfo(currentModule)
				}
				fmt.Fprintln(o.Out, info.String())
				os.Exit(0)
			}

			rest.SetDefaultWarningHandler(warningHandler)

			if cmd.Name() == cobra.ShellCompRequestCmd {
				// This is the __complete or __completeNoDesc command which
				// indicates shell completion has been requested.
				plugin.SetupPluginCompletion(cmd, args)
			}

			opts.Complete()

			// Report configuration that no longer does anything, before any
			// command acts on a belief about it. One line per variable, printed
			// once, and never fatal — the point is that a user who set it finds
			// out, not that the CLI refuses to run.
			helper.WarnDeprecatedEnv(o.IOStreams.ErrOut)

			return initProfiling()
		},
		PersistentPostRunE: func(*cobra.Command, []string) error {
			if err := flushProfiling(); err != nil {
				return err
			}
			if warningsAsErrors {
				count := warningHandler.WarningCount()
				switch count {
				case 0:
					// no warnings
				case 1:
					return fmt.Errorf("%d warning received", count)
				default:
					return fmt.Errorf("%d warnings received", count)
				}
			}
			return nil
		},
	}
	// From this point and forward we get warnings on flags that contain "_" separators
	// when adding them with hyphen instead of the original name.
	cmds.SetGlobalNormalizationFunc(cliflag.WarnWordSepNormalizeFunc)

	flags := cmds.PersistentFlags()

	// The klog flags are added here rather than left to cli.RunNoErrOutput at
	// Execute time, because hiding them has to happen before that call and the
	// later AddFlags is a by-name no-op once they exist.
	logs.AddFlags(flags)

	addProfilingFlags(flags)

	flags.BoolVar(&warningsAsErrors, "warnings-as-errors", warningsAsErrors, "Treat warnings received from the server as errors and exit with a non-zero exit code")

	// Registering our own --version also shadows the one onexstack registers on
	// the global pflag.CommandLine: cobra merges that set into the root at
	// Execute time and skips a name that already exists, which is what keeps the
	// hidden flag the one in effect.
	flags.BoolVar(&printVersion, "version", printVersion, "Print version information and quit.")

	opts.AddFlags(flags)

	// The credential and addressing flags, which internal/harness/util/options has
	// declared since before anything read them.
	//
	// This is the line that makes them real: a struct field with no flag bound to
	// it is a value no environment variable and no YAML key can reach either,
	// because the framework's half of that wiring is the flag set this publishes.
	// Until now the whole `user:` and `gateway:` sections were unreachable — set
	// them in a config file or an environment and viper decoded them into a
	// struct nothing looked at.
	opts.UserOptions.AddFlags(flags)
	opts.GatewayOptions.AddFlags(flags, "gateway")

	// Everything below is still accepted — and still reachable through its
	// environment variable — but is not something `harness options` should make a
	// new user read. The gateway has a default address, the label a default name,
	// and the rest are debugging switches.
	//
	// The hide happens after registration because MarkHidden needs the flag to
	// exist; `user.label` and the gateway group are added by the two calls above.
	for _, name := range []string{
		"v", "vmodule", "log-flush-frequency",
		"profile", "profile-output", "warnings-as-errors", "version",
		"gateway.address", "gateway.certificate-authority",
		"gateway.insecure-skip-tls-verify", "gateway.timeout",
		"user.label",
	} {
		if flags.Lookup(name) != nil {
			_ = flags.MarkHidden(name)
		}
	}

	// Updates hooks to add harness command headers: SIG CLI KEP 859.
	addCmdHeaderHooks(cmds, opts)

	// Normalize all flags that are coming from other packages or pre-configurations
	// a.k.a. change all "_" to "-". e.g. glog package
	flags.SetNormalizeFunc(cliflag.WordSepNormalizeFunc)

	_ = viper.BindPFlags(cmds.PersistentFlags())

	// The loader is handed the variable `--config` was bound to, so it reads the
	// path after cobra has parsed the command line — which is the only moment the
	// value is known.
	//
	// It used to be handed `ptr.To(viper.GetString(clioptions.FlagConfig))`: that
	// reads the key **here**, at construction, before any flag has been parsed,
	// and freezes the answer into a pointer. So `harness --config prod.yaml` had no
	// effect at all — the loader saw "", took its documented fallback (search the
	// default directories), and used whatever it found there. Nothing looked
	// wrong, because an empty path is a legitimate state, not an error.
	//
	// `&opts.Config` is what opts.AddFlags above bound the flag to, so the two
	// cannot drift: whatever `--config` parsed to is exactly what the loader
	// dereferences.
	//
	// The limit this leaves: a `HARNESS_CONFIG` environment variable is decoded
	// into the same field by opts.Complete(), which runs *after* this loader — so
	// it names a config file too late for the first load. The flag is the way to
	// point this CLI at a file; the environment is not.
	cobra.OnInitialize(core.OnInitialize(&opts.Config, "HARNESS", searchDirs(), defaultConfigName))
	cobra.EnableCommandSorting = false
	cmds.PersistentFlags().AddGoFlagSet(flag.CommandLine)

	f := cmdutil.NewFactory(opts)

	groups := templates.CommandGroups{
		{
			Message: "Basic Commands (Beginner):",
			Commands: []*cobra.Command{
				// color.NewCmdColor(f, o.IOStreams),
				// cmd.NewCmdCmd(f, o.IOStreams),
				upgrade.NewUpgradeCmd(f, o.IOStreams),
				// emoji.NewEmojiCmd(f, o.IOStreams),
			},
		},
		{
			Message: "Project Commands:",
			Commands: []*cobra.Command{
				create.NewCmdCreate(f, o.IOStreams),
				// syncproto.NewCmdSyncProto(f, o.IOStreams),
				// quickstart.NewCmdQuickstart(f, o.IOStreams),
				// semver.NewSemverCmd(f, o.IOStreams),
				// addlicense.NewAddlicenseCmd(f, o.IOStreams),
			},
		},
		{
			Message: "Manifest Generation Commands:",
			Commands: []*cobra.Command{
				completion.NewCmdCompletion(o.IOStreams.Out, ""),
			},
		},
		{
			Message: "Troubleshooting and Debugging Commands:",
			Commands: []*cobra.Command{
				sysload.NewSysloadCmd(f, o.IOStreams),
				cleanupzombies.NewCleanupZombiesCmd(f, o.IOStreams),
				// sysload.NewSysloadV2Cmd(f, o.IOStreams),
			},
		},
		{
			Message: "Convention Commands (AI Coding):",
			Commands: []*cobra.Command{
				convention.NewCmdConvention(f, o.IOStreams),
			},
		},
		{
			Message:  "Standard Commands (IT Governance):",
			Commands: []*cobra.Command{
				// standard.NewCmdStandard(f, o.IOStreams),
			},
		},
		{
			Message: "Local Development Commands:",
			Commands: []*cobra.Command{
				compose.NewCmdCompose(f, o.IOStreams),
			},
		},
		{
			Message: "AI Commands:",
			Commands: []*cobra.Command{
				// rag.NewCmdRAG(f, o.IOStreams),
				// prd.NewCmdPRD(f, o.IOStreams),
				// review.NewCmdReview(f, o.IOStreams),
				ide.NewCmdIDE(f, o.IOStreams, func() *cobra.Command { return NewHarnessCommand(o) }),
				// chat.NewCmdChat(f, o.IOStreams, func() *cobra.Command { return NewHarnessCommand(o) }),
				// code.NewCmdCode(f, o.IOStreams),
				// agent.NewCmdAgent(f, o.IOStreams),
				mcp.NewCmdMCP(f, o.IOStreams, func() *cobra.Command { return NewHarnessCommand(o) }),
			},
		},
	}
	groups.Add(cmds)

	filters := []string{"options"}

	// Hide the "alpha" subcommand if there are no alpha commands in this build.
	alpha := NewCmdAlpha(f, o.IOStreams)
	if !alpha.HasSubCommands() {
		filters = append(filters, alpha.Name())
	}

	// Add plugin command group to the list of command groups.
	// The commands are only injected for the scope of showing help and completion, they are not
	// invoked directly.
	// Plugin Command is temporarily removed.
	/*
		pluginCommandGroup := plugin.GetPluginCommandGroup(cmds)
		groups = append(groups, pluginCommandGroup)
	*/

	templates.ActsAsRootCommand(cmds, filters, groups...)

	cmds.AddCommand(alpha)
	// cmds.AddCommand(cmdconfig.NewCmdConfig(f, clientcmd.NewDefaultPathOptions(), o.IOStreams))
	//cmds.AddCommand(plugin.NewCmdPlugin(o.IOStreams))
	cmds.AddCommand(version.NewCmdVersion(f, o.IOStreams))
	cmds.AddCommand(options.NewCmdOptions(o.IOStreams.Out))
	// Hidden: the local asset key service for release testing.
	cmds.AddCommand(assetkeyd.NewCmdAssetKeyd(o.IOStreams))
	// cmds.AddCommand(feishu.NewCmdFeishu(f, o.IOStreams))
	// cmds.AddCommand(authcmd.NewCmdAuth(f, o.IOStreams))
	// cmdFactory produces a fresh copy of the whole harness command tree on
	// every call, which cobrax's in-process MCP execution model requires: each
	// tool invocation gets its own Options structs and flag values, so no
	// state leaks between concurrent or sequential calls.

	// Stop warning about normalization of flags. That makes it possible to
	// add the klog flags later.
	cmds.SetGlobalNormalizationFunc(cliflag.WordSepNormalizeFunc)
	return cmds
}

// addCmdHeaderHooks performs updates on two hooks:
//  1. Modifies the passed "cmds" persistent pre-run function to parse command headers.
//     These headers will be subsequently added as X-headers to every
//     REST call.
//  2. Adds CommandHeaderRoundTripper as a wrapper around the standard
//     RoundTripper. CommandHeaderRoundTripper adds X-Headers then delegates
//     to standard RoundTripper.
//
// For beta, these hooks are updated unless the ONEX_COMMAND_HEADERS environment variable
// is set, and the value of the env var is false (or zero).
// See SIG CLI KEP 859 for more information:
//
//	https://github.com/kubernetes/enhancements/tree/master/keps/sig-cli/859-kubectl-headers
func addCmdHeaderHooks(cmds *cobra.Command, _ *clioptions.Options) {
	// If the feature gate env var is set to "false", then do no add kubectl command headers.
	if value, exists := os.LookupEnv(harnessCmdHeaders); exists {
		if value == "false" || value == "0" {
			klog.V(5).Infoln("harness command headers turned off")
			return
		}
	}
	klog.V(5).Infoln("harness command headers turned on")
	crt := &genericclioptions.CommandHeaderRoundTripper{}
	existingPreRunE := cmds.PersistentPreRunE
	// Add command parsing to the existing persistent pre-run function.
	cmds.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		crt.ParseCommandHeaders(cmd, args)
		return existingPreRunE(cmd, args)
	}
}

func runHelp(cmd *cobra.Command, args []string) {
	_ = cmd.Help()
}

// searchDirs returns the default config file search directories.
func searchDirs() []string {
	// Get the user's home directory.
	homeDir, err := os.UserHomeDir()
	// If the home directory cannot be resolved, print the error and exit.
	cobra.CheckErr(err)
	return []string{filepath.Join(homeDir, defaultHomeDir), "."}
}
