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

// MQServerOptions holds flags and runtime state for the 'create mqserver' command.
type MQServerOptions struct {
	RootDir  string
	ShowTips bool
	Force    bool // --force (inherited from the create command)

	// Service-specific flags (matching types.MQServer YAML fields)
	BinaryName    string   // --binary-name (REQUIRED)
	MQFramework   string   // --mq-framework
	StorageType   string   // --storage-type
	WithOTel      bool     // --with-otel
	WithPreloader bool     // --with-preloader
	AppFramework  string   // --app-framework
	Clients       []string // --clients

	// Project metadata flags
	metadata projectMetadataFlags

	project *types.Project
	genericiooptions.IOStreams
}

var (
	mqserverLongDesc = templates.LongDesc(`
		Create a standalone MQServer (message queue consumer) project.

		USE THIS when the user asks to:
		- Build a Kafka message queue consumer
		- Create an event-driven message processor
		- Build a streaming data pipeline consumer
		- Process messages from a distributed message broker

		This command scaffolds a complete project skeleton containing a single
		MQServer binary (e.g., mb-mqserver). It generates all boilerplate files
		including proto definitions, Kafka-based consumer handlers, biz logic,
		store layer, model, and configuration files.

		No YAML config file is needed — all configuration is done via
		command-line flags.

		DO NOT use this for:
		- REST API / web apps       → use create webserver
		- MCP tool servers          → use create mcpserver
		- Async job workers         → use create jobserver
		- CLI tools                 → use create clitool

		The generated project is identical in structure to one created by
		"harness create project --config <yaml>" with only mqServers defined.

		Available MQ frameworks: kafka.
		Available storage types: mariadb, memory, mysql, postgresql, sqlite.
	`)

	mqserverExamples = templates.Examples(`
		# Create an MQ server project with default settings
		harness create mqserver ./my-mq --binary-name mb-mqserver

		# Create with Kafka and PostgreSQL storage
		harness create mqserver ./mq-svc \
		  --binary-name mb-mqserver \
		  --mq-framework kafka \
		  --storage-type postgresql \
		  --module-path github.com/myorg/mq-svc
	`)
)

// NewMQServerOptions returns default options for create mqserver.
func NewMQServerOptions(ioStreams genericiooptions.IOStreams) *MQServerOptions {
	return &MQServerOptions{
		MQFramework:   known.MQFrameworkKafka,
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

// NewCmdMQServer builds the 'create mqserver' cobra command.
func NewCmdMQServer(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewMQServerOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "mqserver [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a message queue (Kafka) consumer project",
		Long:                  mqserverLongDesc,
		Example:               mqserverExamples,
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
		"REQUIRED. Target binary name for the MQ server (e.g., mb-mqserver). Corresponds to MQServer.binaryName.")
	cmd.Flags().StringVar(&o.MQFramework, "mq-framework", o.MQFramework,
		"Message queue framework to use. Corresponds to MQServer.mqFramework. Supported: kafka, nsq, rabbitmq.")
	cmd.Flags().StringVar(&o.StorageType, "storage-type", o.StorageType,
		"Storage backend type. Corresponds to MQServer.storageType. Supported: etcd, mariadb, memory, mongo, mysql, postgresql, redis, sqlite.")
	cmd.Flags().BoolVar(&o.WithOTel, "with-otel", o.WithOTel,
		"Enable OpenTelemetry tracing and metrics. Corresponds to MQServer.withOTel.")
	cmd.Flags().BoolVar(&o.WithPreloader, "with-preloader", o.WithPreloader,
		"Enable data preloading on startup. Corresponds to MQServer.withPreloader.")
	cmd.Flags().StringVar(&o.AppFramework, "app-framework", o.AppFramework,
		"App entry-point framework. Corresponds to MQServer.appFramework. Supported: onex (pkg/app framework, default), cobra (raw cobra command).")
	cmd.Flags().StringSliceVar(&o.Clients, "clients", o.Clients,
		"Typed client set names to generate (e.g., fake). Corresponds to MQServer.clients.")

	_ = cmd.MarkFlagRequired("binary-name")

	// Enum value shell completion.
	cmdutil.RegisterEnumCompletion(cmd, "mq-framework", known.AvailableMQFrameworks.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "storage-type", known.AvailableStorageTypes.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "app-framework", known.AvailableAppFrameworks.UnsortedList())

	registerProjectMetadataFlags(cmd, &o.metadata)

	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves the root directory, constructs the Project object, and
// fills all derived metadata.
func (o *MQServerOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	mq := &types.MQServer{
		BinaryName:    o.BinaryName,
		MQFramework:   o.MQFramework,
		StorageType:   o.StorageType,
		WithOTel:      o.WithOTel,
		WithPreloader: o.WithPreloader,
		AppFramework:  o.AppFramework,
		Clients:       o.Clients,
	}

	proj := &types.Project{
		Scaffold:  "harness",
		Metadata:  o.metadata.toMetadata(),
		MQServers: []*types.MQServer{mq},
	}

	o.project = buildCompleteProject(correctProjectConfig(proj), o.RootDir)
	return nil
}

// Validate checks required inputs and project consistency.
func (o *MQServerOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it specifies the MQ server binary name (e.g., mb-mqserver)")
	}
	if !known.AvailableMQFrameworks.Has(o.MQFramework) {
		return fmt.Errorf(
			"unsupported mq-framework %q; supported: %s",
			o.MQFramework, strings.Join(known.AvailableMQFrameworks.UnsortedList(), ", "),
		)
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
func (o *MQServerOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	if err := generateProject(o.project, fm, false); err != nil {
		return err
	}

	if err := copyThirdParty(fm, o.RootDir); err != nil {
		return err
	}

	if o.ShowTips {
		printCreationBanner("MQServer", o.RootDir, o.project)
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
