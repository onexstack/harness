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

// ControllerManagerOptions holds flags and runtime state for the
// 'create controller-manager' command.
type ControllerManagerOptions struct {
	RootDir  string
	ShowTips bool

	// Service-specific flags (matching types.ControllerManager YAML fields)
	BinaryName string // --binary-name (REQUIRED)
	Domain     string // --domain
	APIVersion string // --api-version

	// Force overwrites already existing files instead of skipping them. It is
	// bound to the persistent --force/-f flag owned by the parent create command.
	Force bool

	// Project metadata flags
	metadata projectMetadataFlags

	project *types.Project
	genericiooptions.IOStreams
}

var (
	controllermanagerLongDesc = templates.LongDesc(`
		Create a standalone controller aggregation (kube-controller-manager style) project.

		USE THIS when the user asks to:
		- Build a controller aggregation binary that runs many controllers
		- Enable/disable individual controllers via the --controllers flag
		- Run garbage-collection, namespaced-resource and RBAC (clusterrole) controllers

		This command scaffolds a project whose controller manager mirrors
		onexstack/onex/cmd/onex-controller-manager, aggregating controllers under
		internal/controller/ and wiring them into the --controllers option.

		No YAML config file is needed — all configuration is done via flags.

		AFTER creating the controller-manager, use create controller to add
		controllers that watch a CRD resource:
		- create controller-manager → creates the controller aggregation binary
		- create controller          → adds a controller watching a CRD resource

		DO NOT use this for:
		- REST API / web apps          → use create webserver
		- Declarative API server       → use create declserver
		`)

	controllermanagerExamples = templates.Examples(`
		# Create a controller-manager with default settings
		harness create controller-manager ./my-ctrl --binary-name mb-controller-manager

		# Create with a custom config group domain
		harness create controller-manager ./my-ctrl --binary-name mb-controller-manager --domain example.io
		`)
)

// NewControllerManagerOptions returns default options for create controller-manager.
func NewControllerManagerOptions(ioStreams genericiooptions.IOStreams) *ControllerManagerOptions {
	return &ControllerManagerOptions{
		Domain:     "onex.io",
		APIVersion: "v1beta1",
		ShowTips:   true,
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

// NewCmdControllerManager builds the 'create controller-manager' cobra command.
func NewCmdControllerManager(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewControllerManagerOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "controller-manager [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a controller aggregation (kube-controller-manager style) project",
		Long:                  controllermanagerLongDesc,
		Example:               controllermanagerExamples,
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

	cmd.Flags().StringVar(&o.BinaryName, "binary-name", o.BinaryName,
		"REQUIRED. Target binary name for the controller-manager (e.g., mb-controller-manager). Corresponds to ControllerManager.binaryName.")
	cmd.Flags().StringVar(&o.Domain, "domain", o.Domain,
		"Config group domain suffix (e.g., onex.io → group onexcontrollermanager.config.onex.io). Corresponds to ControllerManager.domain.")
	cmd.Flags().StringVar(&o.APIVersion, "api-version", o.APIVersion,
		"Default API version for watched CRD groups (default v1beta1). Corresponds to ControllerManager.apiVersion.")

	_ = cmd.MarkFlagRequired("binary-name")

	registerProjectMetadataFlags(cmd, &o.metadata)

	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves the root directory and constructs the Project object.
func (o *ControllerManagerOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	cm := &types.ControllerManager{
		BinaryName: o.BinaryName,
		Domain:     o.Domain,
		APIVersion: o.APIVersion,
	}

	proj := &types.Project{
		Scaffold:           "harness",
		Metadata:           o.metadata.toMetadata(),
		ControllerManagers: []*types.ControllerManager{cm},
	}

	o.project = buildCompleteProject(correctProjectConfig(proj), o.RootDir)
	return nil
}

// Validate checks required inputs.
func (o *ControllerManagerOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it specifies the controller-manager binary name (e.g., mb-controller-manager)")
	}
	if o.Domain == "" {
		return fmt.Errorf("--domain must not be empty")
	}
	return validateMetadata(o.project.Metadata)
}

// Run generates project files and prints next steps.
func (o *ControllerManagerOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	// Always merge the existing PROJECT: --force only controls whether files on
	// disk are overwritten, never whether the other components registered in
	// this project are dropped. This matches create declserver/create operator.
	if err := generateProject(o.project, fm, false); err != nil {
		return err
	}

	if err := copyThirdParty(fm, o.RootDir); err != nil {
		return err
	}

	if o.ShowTips {
		printCreationBanner("ControllerManager", o.RootDir, o.project)
		fmt.Println(color.WhiteString("$ go mod tidy"), color.CyanString("# tidy dependencies"))
		fmt.Println(color.WhiteString("$ make build BINS=%s", o.BinaryName), color.CyanString("# build %s", o.BinaryName))
		PrintClosingTips(o.project.M.ProjectName)
	}
	return nil
}
