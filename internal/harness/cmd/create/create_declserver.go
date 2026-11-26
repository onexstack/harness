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

// DeclServerOptions holds flags and runtime state for the 'create declserver' command.
type DeclServerOptions struct {
	RootDir  string
	ShowTips bool
	Force    bool // --force (inherited from the create command)

	// Service-specific flags (matching types.DeclServer YAML fields)
	BinaryName string // --binary-name (REQUIRED)
	Domain     string // --domain
	EtcdPrefix string // --etcd-prefix
	APIVersion string // --api-version

	// Project metadata flags
	metadata projectMetadataFlags

	project *types.Project
	genericiooptions.IOStreams
}

var (
	declserverLongDesc = templates.LongDesc(`
		Create a standalone declarative (kube-apiserver style) API server project.

		USE THIS when the user asks to:
		- Build a Kubernetes-style aggregated API server
		- Serve custom resources (CRDs) with REST semantics
		- Build an extension API server delegating to kube-apiserver

		This command scaffolds a project whose API server mirrors the upstream
		generic control plane sample
		(k8s.io/kubernetes/pkg/controlplane/apiserver/samples/generic): the generic
		control plane is imported from k8s.io/kubernetes unchanged, while
		internal/apiserver holds the project-specific API surface and
		internal/webhooks holds webhooks.

		No YAML config file is needed — all configuration is done via flags.

		AFTER creating the declserver, use create crd to add REST resources:
		- create declserver → creates the declarative API server skeleton
		- create crd         → adds a REST resource (CRD) to an existing declserver

		DO NOT use this for:
		- REST API / web apps          → use create webserver
		- MCP tool servers             → use create mcpserver
		- Async job workers            → use create jobserver
		`)

	declserverExamples = templates.Examples(`
		# Create a declarative API server with default settings
		harness create declserver ./my-apiserver --binary-name mb-apiserver

		# Create with a custom API group domain
		harness create declserver ./my-apiserver --binary-name mb-apiserver --domain example.io
		`)
)

// NewDeclServerOptions returns default options for create declserver.
func NewDeclServerOptions(ioStreams genericiooptions.IOStreams) *DeclServerOptions {
	return &DeclServerOptions{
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

// NewCmdDeclServer builds the 'create declserver' cobra command.
func NewCmdDeclServer(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewDeclServerOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "declserver [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a declarative (kube-apiserver style) API server project",
		Long:                  declserverLongDesc,
		Example:               declserverExamples,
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
		"REQUIRED. Target binary name for the declserver (e.g., mb-apiserver). Corresponds to DeclServer.binaryName.")
	cmd.Flags().StringVar(&o.Domain, "domain", o.Domain,
		"API group domain suffix (e.g., onex.io → group apps.onex.io). Corresponds to DeclServer.domain.")
	cmd.Flags().StringVar(&o.EtcdPrefix, "etcd-prefix", o.EtcdPrefix,
		"Storage prefix in etcd (default /registry/<domain>). Corresponds to DeclServer.etcdPrefix.")
	cmd.Flags().StringVar(&o.APIVersion, "api-version", o.APIVersion,
		"Default API version for generated CRD groups (default v1beta1). Corresponds to DeclServer.apiVersion.")

	_ = cmd.MarkFlagRequired("binary-name")

	registerProjectMetadataFlags(cmd, &o.metadata)

	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves the root directory and constructs the Project object.
func (o *DeclServerOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	ds := &types.DeclServer{
		BinaryName: o.BinaryName,
		Domain:     o.Domain,
		EtcdPrefix: o.EtcdPrefix,
		APIVersion: o.APIVersion,
	}

	proj := &types.Project{
		Scaffold:    "harness",
		Metadata:    o.metadata.toMetadata(),
		DeclServers: []*types.DeclServer{ds},
	}

	o.project = buildCompleteProject(correctProjectConfig(proj), o.RootDir)
	return nil
}

// Validate checks required inputs.
func (o *DeclServerOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it specifies the declserver binary name (e.g., mb-apiserver)")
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
func (o *DeclServerOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	if err := generateProject(o.project, fm, false); err != nil {
		return err
	}

	if err := copyThirdParty(fm, o.RootDir); err != nil {
		return err
	}

	if o.ShowTips {
		printCreationBanner("DeclServer", o.RootDir, o.project)
		fmt.Println(color.WhiteString("$ go mod tidy"), color.CyanString("# tidy dependencies"))
		fmt.Println(color.WhiteString("$ make build BINS=%s", o.BinaryName), color.CyanString("# build %s", o.BinaryName))
		PrintClosingTips(o.project.M.ProjectName)
	}
	return nil
}
