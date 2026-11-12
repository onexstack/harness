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

// OperatorOptions holds flags and runtime state for the 'create operator' command.
type OperatorOptions struct {
	RootDir  string
	ShowTips bool
	Force    bool // --force (inherited from the create command)

	// Service-specific flags (matching types.Operator YAML fields)
	BinaryName string // --binary-name (REQUIRED)
	Domain     string // --domain
	APIVersion string // --api-version
	Group      string // --group (CRD API group)
	Set        string // --set (controller set dir)
	WithSample bool   // --with-sample

	// Project metadata flags
	metadata projectMetadataFlags

	project *types.Project
	genericiooptions.IOStreams
}

var (
	operatorLongDesc = templates.LongDesc(`
		Create a standalone controller-runtime operator project.

		USE THIS when the user asks to:
		- Build a Kubernetes operator that owns CRDs and their reconcilers
		- Run controller-runtime reconcilers against custom resources

		This command scaffolds a project whose operator mirrors
		onexstack/onex/cmd/onex-job-controller: a single binary that owns a set of
		CRDs (pkg/apis/<group>/<version>) and their reconcilers
		(internal/controller/<set>/<kind>), plus a component config.

		No YAML config file is needed — all configuration is done via flags.

		AFTER creating the operator, use create operator-api to add CRDs and
		controllers:
		- create operator     → creates the operator skeleton
		- create operator-api → adds a CRD + its reconciler to the operator

		Pass --with-sample to also generate the cronjob/job example operator that
		matches onex-job-controller (CRDs + controllers + business logic).

		DO NOT use this for:
		- REST API / web apps        → use create webserver
		- Declarative API server     → use create declserver
		- Controller aggregation     → use create controller-manager
		`)

	operatorExamples = templates.Examples(`
		# Create an operator skeleton with default settings
		harness create operator ./my-op --binary-name mb-operator

		# Create the example operator (cronjob + job CRDs and controllers)
		harness create operator ./my-op --binary-name onex-job-controller --with-sample
		`)
)

// NewOperatorOptions returns default options for create operator.
func NewOperatorOptions(ioStreams genericiooptions.IOStreams) *OperatorOptions {
	return &OperatorOptions{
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

// NewCmdOperator builds the 'create operator' cobra command.
func NewCmdOperator(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewOperatorOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "operator [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a standalone controller-runtime operator project",
		Long:                  operatorLongDesc,
		Example:               operatorExamples,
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
		"REQUIRED. Target binary name for the operator (e.g., onex-job-controller). Corresponds to Operator.binaryName.")
	cmd.Flags().StringVar(&o.Domain, "domain", o.Domain,
		"API group domain suffix (e.g., onex.io → group batch.onex.io). Corresponds to Operator.domain.")
	cmd.Flags().StringVar(&o.APIVersion, "api-version", o.APIVersion,
		"Default API version for generated CRD groups (default v1beta1). Corresponds to Operator.apiVersion.")
	cmd.Flags().StringVar(&o.Group, "group", o.Group,
		"CRD API group short name (e.g., batch), used for pkg/apis/<group>. Corresponds to Operator.group.")
	cmd.Flags().StringVar(&o.Set, "set", o.Set,
		"Controller set directory name under internal/controller (e.g., job). Defaults to --group. Corresponds to Operator.set.")
	cmd.Flags().BoolVar(&o.WithSample, "with-sample", o.WithSample,
		"Generate the onex-job-controller example operator (cronjob + job CRDs, controllers and business logic). Corresponds to Operator.sample.")

	_ = cmd.MarkFlagRequired("binary-name")

	registerProjectMetadataFlags(cmd, &o.metadata)

	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves the root directory and constructs the Project object.
func (o *OperatorOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	// The example operator (onex-job-controller) always uses API group "batch"
	// and controller set "job" to faithfully reproduce the original layout.
	if o.WithSample {
		o.Group = "batch"
		o.Set = "job"
	}

	op := &types.Operator{
		BinaryName: o.BinaryName,
		Domain:     o.Domain,
		APIVersion: o.APIVersion,
		Group:      o.Group,
		Set:        o.Set,
		Sample:     o.WithSample,
	}

	if o.WithSample {
		op.Resources = []*types.CRDGen{{Group: "batch", Version: o.APIVersion, Kind: "cronjob"}, {Group: "batch", Version: o.APIVersion, Kind: "job"}}
		op.Controllers = []*types.ControllerGen{{Group: "batch", Version: o.APIVersion, Kind: "cronjob"}, {Group: "batch", Version: o.APIVersion, Kind: "job"}}
	}

	proj := &types.Project{
		Scaffold:  "harness",
		Metadata:  o.metadata.toMetadata(),
		Operators: []*types.Operator{op},
	}

	o.project = buildCompleteProject(correctProjectConfig(proj), o.RootDir)
	return nil
}

// Validate checks required inputs.
func (o *OperatorOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it specifies the operator binary name (e.g., onex-job-controller)")
	}
	if o.Domain == "" {
		return fmt.Errorf("--domain must not be empty")
	}
	if o.APIVersion == "" {
		return fmt.Errorf("--api-version must not be empty")
	}
	return validateMetadata(o.project.Metadata)
}

// Run generates project files and prints next steps.
func (o *OperatorOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	if err := generateProject(o.project, fm, false); err != nil {
		return err
	}

	if err := copyThirdParty(fm, o.RootDir); err != nil {
		return err
	}

	if o.ShowTips {
		printCreationBanner("Operator", o.RootDir, o.project)
		fmt.Println(color.WhiteString("$ go mod tidy"), color.CyanString("# tidy dependencies"))
		fmt.Println(color.WhiteString("$ make build BINS=%s", o.BinaryName), color.CyanString("# build %s", o.BinaryName))
		PrintClosingTips(o.project.M.ProjectName)
	}
	return nil
}
