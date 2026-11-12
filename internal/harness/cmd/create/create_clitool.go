package create

import (
	"fmt"

	"github.com/fatih/color"
	"github.com/feizaonet/cobrax"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/types"
)

// CLIToolOptions holds flags and runtime state for the 'create clitool' command.
type CLIToolOptions struct {
	RootDir  string
	ShowTips bool
	Force    bool // --force (inherited from the create command)

	// Service-specific flags (matching types.CLITool YAML fields)
	BinaryName string   // --binary-name (REQUIRED)
	Clients    []string // --clients

	// Project metadata flags
	metadata projectMetadataFlags

	project *types.Project
	genericiooptions.IOStreams
}

var (
	clitoolLongDesc = templates.LongDesc(`
		Create a standalone CLITool (command-line tool) project.

		USE THIS when the user asks to:
		- Build a custom CLI tool / command-line utility
		- Create a management or admin CLI (e.g., "mbctl", "myappctl")
		- Build a developer tool or automation script wrapper

		This command scaffolds a complete project skeleton containing a single
		CLITool binary (e.g., mbctl). It generates all boilerplate files
		including a cobra command tree, flag parsing, and subcommand
		registration under cmd/.

		No YAML config file is needed — all configuration is done via
		command-line flags.

		DO NOT use this for:
		- REST API / web apps       → use create webserver
		- MCP tool servers          → use create mcpserver
		- Async job workers         → use create jobserver
		- Message queue consumers   → use create mqserver

		The generated project is identical in structure to one created by
		"harness create project --config <yaml>" with only cliTools defined.
	`)

	clitoolExamples = templates.Examples(`
		# Create a CLI tool project with default settings
		harness create clitool ./my-cli --binary-name mbctl

		# Create with custom module path
		harness create clitool ./my-cli \
		  --binary-name myctl \
		  --module-path github.com/myorg/myctl
	`)
)

// NewCLIToolOptions returns default options for create clitool.
func NewCLIToolOptions(ioStreams genericiooptions.IOStreams) *CLIToolOptions {
	return &CLIToolOptions{
		ShowTips: true,
		metadata: projectMetadataFlags{
			Author:           known.DefaultAuthor,
			Email:            known.DefaultEmail,
			DeploymentMethod: known.DeploymentModeDocker,
			MakefileMode:     known.MakefileModeUnstructured,
			DockerfileMode:   known.DockerfileModeCombined,
			DistrolessMode:   "auto",
		},
		IOStreams: ioStreams,
	}
}

// NewCmdCLITool builds the 'create clitool' cobra command.
func NewCmdCLITool(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewCLIToolOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "clitool [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a command-line tool (CLI) project",
		Long:                  clitoolLongDesc,
		Example:               clitoolExamples,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.MaximumNArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationArgPrefix + "0": "Target directory for the new project. Defaults to the current working directory if not specified.",
		},
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, cmd, args))
			cmdutil.CheckErr(o.Validate(cmd, args))
			cmdutil.CheckErr(o.Run(f, o.IOStreams, args))
		},
	}

	// Service-specific flags
	cmd.Flags().StringVar(&o.BinaryName, "binary-name", o.BinaryName,
		"REQUIRED. Target binary name for the CLI tool (e.g., mbctl). Corresponds to CLITool.binaryName.")
	cmd.Flags().StringSliceVar(&o.Clients, "clients", o.Clients,
		"Typed client set names to generate (e.g., fake). Corresponds to CLITool.clients.")

	_ = cmd.MarkFlagRequired("binary-name")

	registerProjectMetadataFlags(cmd, &o.metadata)

	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves the root directory, constructs the Project object, and
// fills all derived metadata.
func (o *CLIToolOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	cli := &types.CLITool{
		BinaryName: o.BinaryName,
		Clients:    o.Clients,
	}

	proj := &types.Project{
		Scaffold: "harness",
		Metadata: o.metadata.toMetadata(),
		CLITools: []*types.CLITool{cli},
	}

	o.project = buildCompleteProject(correctProjectConfig(proj), o.RootDir)
	return nil
}

// Validate checks required inputs and project consistency.
func (o *CLIToolOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it specifies the CLI tool binary name (e.g., mbctl)")
	}
	return validateMetadata(o.project.Metadata)
}

// Run generates project files and prints next steps.
func (o *CLIToolOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	if err := generateProject(o.project, fm, false); err != nil {
		return err
	}

	if err := copyThirdParty(fm, o.RootDir); err != nil {
		return err
	}

	if o.ShowTips {
		printCreationBanner("CLITool", o.RootDir, o.project)
		if o.project.Metadata.MakefileMode != known.MakefileModeNone {
			fmt.Println(color.WhiteString("$ make deps"), color.CyanString("# install required tools"))
			fmt.Println(color.WhiteString("$ go mod tidy"), color.CyanString("# tidy dependencies"))
			fmt.Println(color.WhiteString("$ make build BINS=%s", o.BinaryName), color.CyanString("# build %s", o.BinaryName))
		}
		PrintClosingTips(o.project.M.ProjectName)
	}
	return nil
}
