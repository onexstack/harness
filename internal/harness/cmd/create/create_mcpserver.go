package create

import (
	"fmt"
	"strings"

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

// MCPServerOptions holds flags and runtime state for the 'create mcpserver' command.
type MCPServerOptions struct {
	RootDir  string
	ShowTips bool
	Force    bool // --force (inherited from the create command)

	// Service-specific flags (matching types.MCPServer YAML fields)
	BinaryName    string   // --binary-name (REQUIRED)
	StorageType   string   // --storage-type
	WithOTel      bool     // --with-otel
	WithPreloader bool     // --with-preloader
	AppFramework  string   // --app-framework
	Namespaces    []string // --namespaces
	Clients       []string // --clients

	// Project metadata flags
	metadata projectMetadataFlags

	project *types.Project
	genericiooptions.IOStreams
}

var (
	mcpserverLongDesc = templates.LongDesc(`
		Create a standalone MCPServer (Model Context Protocol server) project.

		USE THIS when the user asks to:
		- Build an MCP (Model Context Protocol) tool server
		- Create a server that exposes tools for AI assistants (e.g., Claude)
		- Build a custom MCP integration (Slack, database, API gateway, etc.)

		This command scaffolds a complete project skeleton containing a single
		MCPServer binary (e.g., mb-mcpserver). It generates all boilerplate files
		including tool namespace registration, store layer, model, and
		configuration files for exposing MCP tools via stdio/SSE/streamable-HTTP.

		No YAML config file is needed — all configuration is done via
		command-line flags.

		DO NOT use this for:
		- REST API / web apps → use create webserver
		- Async job workers    → use create jobserver
		- Message queue consumers → use create mqserver
		- CLI tools            → use create clitool

		The generated project is identical in structure to one created by
		"harness create project --config <yaml>" with only mcpServers defined.

		Available storage types: mariadb, memory, mysql, postgresql, sqlite.
	`)

	mcpserverExamples = templates.Examples(`
		# Create an MCP server project with default settings
		harness create mcpserver ./my-mcp --binary-name mb-mcpserver

		# Create with tool namespaces and PostgreSQL storage
		harness create mcpserver ./mcp-svc \
		  --binary-name mb-mcpserver \
		  --storage-type postgresql \
		  --namespaces search,notify \
		  --module-path github.com/myorg/mcp-svc
	`)
)

// NewMCPServerOptions returns default options for create mcpserver.
func NewMCPServerOptions(ioStreams genericiooptions.IOStreams) *MCPServerOptions {
	return &MCPServerOptions{
		StorageType:   known.StorageTypeMemory,
		WithOTel:      true,
		WithPreloader: true,
		AppFramework:  known.AppFrameworkOneX,
		ShowTips:      true,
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

// NewCmdMCPServer builds the 'create mcpserver' cobra command.
func NewCmdMCPServer(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewMCPServerOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "mcpserver [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create an MCP (Model Context Protocol) tool server project",
		Long:                  mcpserverLongDesc,
		Example:               mcpserverExamples,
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
		"REQUIRED. Target binary name for the MCP server (e.g., mb-mcpserver). Corresponds to MCPServer.binaryName.")
	cmd.Flags().StringVar(&o.StorageType, "storage-type", o.StorageType,
		"Storage backend type. Corresponds to MCPServer.storageType. Supported: etcd, mariadb, memory, mongo, mysql, postgresql, redis, sqlite.")
	cmd.Flags().BoolVar(&o.WithOTel, "with-otel", o.WithOTel,
		"Enable OpenTelemetry tracing and metrics. Corresponds to MCPServer.withOTel.")
	cmd.Flags().BoolVar(&o.WithPreloader, "with-preloader", o.WithPreloader,
		"Enable data preloading on startup. Corresponds to MCPServer.withPreloader.")
	cmd.Flags().StringVar(&o.AppFramework, "app-framework", o.AppFramework,
		"App entry-point framework. Corresponds to MCPServer.appFramework. Supported: onex (pkg/app framework, default), cobra (raw cobra command).")
	cmd.Flags().StringSliceVar(&o.Namespaces, "namespaces", o.Namespaces,
		"MCP tool namespace kinds to pre-define in snake_case (e.g., search,notify). Corresponds to MCPServer.namespaces.")
	cmd.Flags().StringSliceVar(&o.Clients, "clients", o.Clients,
		"Typed client set names to generate (e.g., fake). Corresponds to MCPServer.clients.")

	_ = cmd.MarkFlagRequired("binary-name")

	// Enum value shell completion.
	cmdutil.RegisterEnumCompletion(cmd, "storage-type", known.AvailableStorageTypes.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "app-framework", known.AvailableAppFrameworks.UnsortedList())

	registerProjectMetadataFlags(cmd, &o.metadata)

	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves the root directory, constructs the Project object, and
// fills all derived metadata.
func (o *MCPServerOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	mcp := &types.MCPServer{
		BinaryName:    o.BinaryName,
		StorageType:   o.StorageType,
		WithOTel:      o.WithOTel,
		WithPreloader: o.WithPreloader,
		AppFramework:  o.AppFramework,
		Namespaces:    o.Namespaces,
		Clients:       o.Clients,
	}

	proj := &types.Project{
		Scaffold:   "harness",
		Metadata:   o.metadata.toMetadata(),
		MCPServers: []*types.MCPServer{mcp},
	}

	o.project = buildCompleteProject(correctProjectConfig(proj), o.RootDir)
	return nil
}

// Validate checks required inputs and project consistency.
func (o *MCPServerOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it specifies the MCP server binary name (e.g., mb-mcpserver)")
	}
	if !known.AvailableStorageTypes.Has(o.StorageType) {
		return fmt.Errorf(
			"unsupported storage-type %q; supported: %s",
			o.StorageType, strings.Join(known.AvailableStorageTypes.UnsortedList(), ", "),
		)
	}
	if !known.AvailableAppFrameworks.Has(o.AppFramework) {
		return fmt.Errorf(
			"unsupported app-framework %q; supported: %s",
			o.AppFramework, strings.Join(known.AvailableAppFrameworks.UnsortedList(), ", "),
		)
	}
	return validateMetadata(o.project.Metadata)
}

// Run generates project files and prints next steps.
func (o *MCPServerOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	if err := generateProject(o.project, fm, false); err != nil {
		return err
	}

	if err := copyThirdParty(fm, o.RootDir); err != nil {
		return err
	}

	if o.ShowTips {
		printCreationBanner("MCPServer", o.RootDir, o.project)
		if o.project.Metadata.MakefileMode != known.MakefileModeNone {
			fmt.Println(color.WhiteString("$ make deps"), color.CyanString("# install required tools"))
			fmt.Println(color.WhiteString("$ make protoc"), color.CyanString("# compile protobuf files"))
			fmt.Println(color.WhiteString("$ go mod tidy"), color.CyanString("# tidy dependencies"))
			fmt.Println(color.WhiteString("$ make build BINS=%s", o.BinaryName), color.CyanString("# build %s", o.BinaryName))
		}
		PrintClosingTips(o.project.M.ProjectName)
	}
	return nil
}
