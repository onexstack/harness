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
	"code.feizaonet.com/ai/harness/internal/harness/validation"
)

// JobServerOptions holds flags and runtime state for the 'create jobserver' command.
type JobServerOptions struct {
	RootDir  string
	ShowTips bool
	Force    bool // --force (inherited from the create command)

	// Service-specific flags (matching types.JobServer YAML fields)
	BinaryName     string   // --binary-name (REQUIRED)
	StorageType    string   // --storage-type
	DisableCronJob bool     // --disable-cron-job
	WithOTel       bool     // --with-otel
	WithPreloader  bool     // --with-preloader
	AppFramework   string   // --app-framework
	Clients        []string // --clients

	// Project metadata flags
	metadata projectMetadataFlags

	project *types.Project
	genericiooptions.IOStreams
}

var (
	jobserverLongDesc = templates.LongDesc(`
		Create a standalone JobServer (async job / cron job consumer) project.

		USE THIS when the user asks to:
		- Build an async task processing / background job system
		- Create a scheduled / cron job worker
		- Build a task queue consumer (e.g., "notification sender",
		  "report generator", "data sync worker")

		This command scaffolds a complete project skeleton containing a single
		JobServer binary (e.g., mb-jobserver). It generates all boilerplate files
		including watcher definitions, store layer, model, and
		configuration files for consuming async jobs and cron jobs.

		No YAML config file is needed — all configuration is done via
		command-line flags.

		AFTER creating the jobserver, use create job to add per-resource async
		job handlers to it:
		- create jobserver → creates the job server binary itself
		- create job       → adds async job handlers for specific resource kinds
		                     (e.g., post, like) to an existing jobserver

		This mirrors:  create webserver + create api  for REST API servers.

		DO NOT use this for:
		- Adding resources to an existing jobserver → use create job
		- REST API / web apps       → use create webserver
		- MCP tool servers          → use create mcpserver
		- Message queue consumers   → use create mqserver
		- CLI tools                 → use create clitool

		The generated project is identical in structure to one created by
		"harness create project --config <yaml>" with only jobServers defined.

		Available storage types: mariadb, memory, mysql, postgresql, sqlite.
	`)

	jobserverExamples = templates.Examples(`
		# Create a Job server project with default settings
		harness create jobserver ./my-job --binary-name mb-jobserver

		# Create with PostgreSQL storage and cron job support
		harness create jobserver ./job-svc \
		  --binary-name mb-jobserver \
		  --storage-type postgresql \
		  --disable-cron-job=false \
		  --module-path github.com/myorg/job-svc
	`)
)

// NewJobServerOptions returns default options for create jobserver.
func NewJobServerOptions(ioStreams genericiooptions.IOStreams) *JobServerOptions {
	return &JobServerOptions{
		StorageType:    known.StorageTypeMemory,
		DisableCronJob: true,
		WithOTel:       true,
		WithPreloader:  true,
		AppFramework:   known.AppFrameworkOneX,
		ShowTips:       true,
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

// NewCmdJobServer builds the 'create jobserver' cobra command.
func NewCmdJobServer(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewJobServerOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "jobserver [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create an async job / cron job consumer project",
		Long:                  jobserverLongDesc,
		Example:               jobserverExamples,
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
		"REQUIRED. Target binary name for the job server (e.g., mb-jobserver). Corresponds to JobServer.binaryName.")
	cmd.Flags().StringVar(&o.StorageType, "storage-type", o.StorageType,
		"Storage backend type. Corresponds to JobServer.storageType. Supported: etcd, mariadb, memory, mongo, mysql, postgresql, redis, sqlite.")
	cmd.Flags().BoolVar(&o.DisableCronJob, "disable-cron-job", o.DisableCronJob,
		"Disable cron job support in the generated project. Corresponds to JobServer.disableCronJob.")
	cmd.Flags().BoolVar(&o.WithOTel, "with-otel", o.WithOTel,
		"Enable OpenTelemetry tracing and metrics. Corresponds to JobServer.withOTel.")
	cmd.Flags().BoolVar(&o.WithPreloader, "with-preloader", o.WithPreloader,
		"Enable data preloading on startup. Corresponds to JobServer.withPreloader.")
	cmd.Flags().StringVar(&o.AppFramework, "app-framework", o.AppFramework,
		"App entry-point framework. Corresponds to JobServer.appFramework. Supported: onex (pkg/app framework, default), cobra (raw cobra command).")
	cmd.Flags().StringSliceVar(&o.Clients, "clients", o.Clients,
		"Typed client set names to generate (e.g., fake). Corresponds to JobServer.clients.")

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
func (o *JobServerOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	job := &types.JobServer{
		BinaryName:     o.BinaryName,
		StorageType:    o.StorageType,
		DisableCronJob: o.DisableCronJob,
		WithOTel:       o.WithOTel,
		WithPreloader:  o.WithPreloader,
		AppFramework:   o.AppFramework,
		Clients:        o.Clients,
	}

	proj := &types.Project{
		Scaffold:   "harness",
		Metadata:   o.metadata.toMetadata(),
		JobServers: []*types.JobServer{job},
	}

	o.project = buildCompleteProject(correctProjectConfig(proj), o.RootDir)
	return nil
}

// Validate checks required inputs and project consistency.
func (o *JobServerOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it specifies the job server binary name (e.g., mb-jobserver)")
	}
	if err := validation.ValidateBinaryName(o.BinaryName); err != nil {
		return fmt.Errorf("--binary-name: %w", err)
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
func (o *JobServerOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	if err := generateProject(o.project, fm, false); err != nil {
		return err
	}

	if err := copyThirdParty(fm, o.RootDir); err != nil {
		return err
	}

	if o.ShowTips {
		printCreationBanner("JobServer", o.RootDir, o.project)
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
