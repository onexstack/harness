package create

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/enescakir/emoji"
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

// WebServerOptions holds flags and runtime state for the 'create webserver' command.
// Every CLI flag maps directly to a field in types.WebServer or types.Metadata.
type WebServerOptions struct {
	RootDir  string
	ShowTips bool
	Force    bool // --force (inherited from the create command)

	// Service-specific flags (matching types.WebServer YAML fields)
	BinaryName      string   // --binary-name (REQUIRED)
	WebFramework    string   // --web-framework
	GRPCServiceName string   // --grpc-service-name
	StorageType     string   // --storage-type
	WithHealthz     bool     // --with-healthz
	WithUser        bool     // --with-user
	WithOTel        bool     // --with-otel
	WithWS          bool     // --with-ws
	WithPreloader   bool     // --with-preloader
	ServiceRegistry string   // --service-registry
	AppFramework    string   // --app-framework
	SDKType         string   // --sdk-type
	Clients         []string // --clients
	OpenAPISpec     string   // --openapi-spec

	// Project metadata flags (shared across all create <type> commands)
	metadata projectMetadataFlags

	project *types.Project
	genericiooptions.IOStreams
}

var (
	webserverLongDesc = templates.LongDesc(fmt.Sprintf(`
		Create a backend REST API / web server project. This is the PRIMARY
		command for building web applications and API services.

		USE THIS when the user asks to:
		- Build a web application or API backend (e.g., "blog system",
		  "e-commerce API", "user management system", "inventory manager")
		- Create an HTTP REST API service
		- Build a management/admin panel backend
		- Develop any server-side application that handles HTTP requests

		This command scaffolds a complete project skeleton containing a single
		WebServer binary (e.g., mb-apiserver). No YAML config file is needed —
		all configuration is done via command-line flags.

		DO NOT use this for:
		- Demo/learning projects → use create quickstart
		- MCP tool servers           → use create mcpserver
		- Async job workers          → use create jobserver
		- Message queue consumers    → use create mqserver
		- Standalone CLI tools       → use create clitool
		- Multi-service projects     → use create project -c config.yaml

		The generated project is identical in structure to one created by
		"harness create project --config <yaml>" with only webServers defined.

		Available storage types: %s.
		Available web frameworks (default gin): %s.
		Available sdk types: %s (default is inferred from the web framework).
		Available service registries: %s.
		Available deployment methods: %s.
	`,
		sortedJoin(known.AvailableStorageTypes.UnsortedList()),
		sortedJoin(known.AvailableWebFrameworks.UnsortedList()),
		sortedJoin(known.AvailableSDKTypes.UnsortedList()),
		sortedJoin(known.AvailableServiceRegistry.UnsortedList()),
		sortedJoin(known.AvailableDeploymentModes.UnsortedList()),
	))

	webserverExamples = templates.Examples(`
		# Create a webserver project with gin framework and memory storage
		harness create webserver ./my-api --binary-name mb-apiserver

		# Create with PostgreSQL storage and gRPC framework
		harness create webserver ./grpc-svc \
		  --binary-name mb-apiserver \
		  --web-framework grpc \
		  --storage-type postgresql \
		  --with-user \
		  --module-path github.com/myorg/grpc-svc

		# Create with Kubernetes deployment and structured Makefile
		harness create webserver ./enterprise-api \
		  --binary-name mb-apiserver \
		  --web-framework gin \
		  --deployment-method kubernetes \
		  --makefile-mode structured \
		  --registry-prefix docker.io/company \
		  --with-healthz \
		  --with-ws
	`)
)

// NewWebServerOptions returns default options for create webserver.
func NewWebServerOptions(ioStreams genericiooptions.IOStreams) *WebServerOptions {
	return &WebServerOptions{
		WebFramework:    known.WebFrameworkGin,
		StorageType:     known.StorageTypeMemory,
		WithHealthz:     true,
		WithOTel:        true,
		WithWS:          true,
		WithPreloader:   true,
		ServiceRegistry: known.ServiceRegistryNone,
		AppFramework:    known.AppFrameworkOneX,
		ShowTips:        true,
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

// NewCmdWebServer builds the 'create webserver' cobra command.
func NewCmdWebServer(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewWebServerOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "webserver [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a REST API / web server project (primary command for web apps and APIs)",
		Long:                  webserverLongDesc,
		Example:               webserverExamples,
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
		"REQUIRED. Target binary name for the web server (e.g., mb-apiserver). Corresponds to WebServer.binaryName.")
	cmd.Flags().StringVar(&o.WebFramework, "web-framework", o.WebFramework,
		"Web framework to use. Corresponds to WebServer.webFramework. Defaults to gin. Supported: "+
			sortedJoin(known.AvailableWebFrameworks.UnsortedList())+".")
	cmd.Flags().StringVar(&o.GRPCServiceName, "grpc-service-name", o.GRPCServiceName,
		"gRPC service name (only effective when web-framework is grpc or grpc-gateway). Corresponds to WebServer.grpcServiceName.")
	cmd.Flags().StringVar(&o.StorageType, "storage-type", o.StorageType,
		"Storage backend type. Corresponds to WebServer.storageType. Supported: "+
			sortedJoin(known.AvailableStorageTypes.UnsortedList())+".")
	cmd.Flags().BoolVar(&o.WithHealthz, "with-healthz", o.WithHealthz,
		"Include a health check endpoint (/healthz). Corresponds to WebServer.withHealthz.")
	cmd.Flags().BoolVar(&o.WithUser, "with-user", o.WithUser,
		"Include user authentication and authorization logic. Corresponds to WebServer.withUser.")
	cmd.Flags().BoolVar(&o.WithOTel, "with-otel", o.WithOTel,
		"Enable OpenTelemetry tracing and metrics. Corresponds to WebServer.withOTel.")
	cmd.Flags().BoolVar(&o.WithWS, "with-ws", o.WithWS,
		"Enable WebSocket support (only effective with gin framework). Corresponds to WebServer.withWS.")
	cmd.Flags().BoolVar(&o.WithPreloader, "with-preloader", o.WithPreloader,
		"Enable data preloading on startup. Corresponds to WebServer.withPreloader.")
	cmd.Flags().StringVar(&o.ServiceRegistry, "service-registry", o.ServiceRegistry,
		"Service registry type for discovery. Corresponds to WebServer.serviceRegistry. Supported: "+
			sortedJoin(known.AvailableServiceRegistry.UnsortedList())+".")
	cmd.Flags().StringVar(&o.AppFramework, "app-framework", o.AppFramework,
		"App entry-point framework. Corresponds to WebServer.appFramework. Supported: onex (pkg/app framework, default), cobra (raw cobra command).")
	cmd.Flags().StringVar(&o.SDKType, "sdk-type", o.SDKType,
		"SDK type to generate: grpc, rest, both. Default is inferred from --web-framework. Corresponds to WebServer.sdkType.")
	cmd.Flags().StringSliceVar(&o.Clients, "clients", o.Clients,
		"Typed client set names to generate (e.g., fake, oss). Corresponds to WebServer.clients.")
	cmd.Flags().StringVarP(&o.OpenAPISpec, "openapi-spec", "s", o.OpenAPISpec,
		"Path to an OpenAPI 3.0/3.1 JSON/YAML spec to generate CRUD resources from after scaffolding.")

	_ = cmd.MarkFlagRequired("binary-name")

	// Enum value shell completion.
	cmdutil.RegisterEnumCompletion(cmd, "web-framework", known.AvailableWebFrameworks.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "storage-type", known.AvailableStorageTypes.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "service-registry", known.AvailableServiceRegistry.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "app-framework", known.AvailableAppFrameworks.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "sdk-type", known.AvailableSDKTypes.UnsortedList())

	// Shared metadata flags
	registerProjectMetadataFlags(cmd, &o.metadata)

	// Hidden flags
	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves the root directory, constructs the Project object, and
// fills all derived metadata.
func (o *WebServerOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	// Resolve root directory
	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	// Build WebServer struct from CLI flags
	ws := &types.WebServer{
		BinaryName:      o.BinaryName,
		WebFramework:    o.WebFramework,
		GRPCServiceName: o.GRPCServiceName,
		StorageType:     o.StorageType,
		WithHealthz:     o.WithHealthz,
		WithUser:        o.WithUser,
		WithOTel:        o.WithOTel,
		WithWS:          o.WithWS,
		WithPreloader:   o.WithPreloader,
		ServiceRegistry: o.ServiceRegistry,
		AppFramework:    o.AppFramework,
		SDKType:         o.SDKType,
		Clients:         o.Clients,
	}

	// Build Project with only WebServers populated
	proj := &types.Project{
		Scaffold:   "harness",
		Metadata:   o.metadata.toMetadata(),
		WebServers: []*types.WebServer{ws},
	}

	// Fill derived metadata and complete service types
	o.project = buildCompleteProject(correctProjectConfig(proj), o.RootDir)

	return nil
}

// Validate checks required inputs and project consistency.
func (o *WebServerOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it specifies the web server binary name (e.g., mb-apiserver)")
	}

	// Validate web framework
	if !known.AvailableWebFrameworks.Has(o.WebFramework) {
		return fmt.Errorf(
			"unsupported web-framework %q; supported: %s",
			o.WebFramework, strings.Join(known.AvailableWebFrameworks.UnsortedList(), ", "),
		)
	}

	// Validate storage type
	if !known.AvailableStorageTypes.Has(o.StorageType) {
		return fmt.Errorf(
			"unsupported storage-type %q; supported: %s",
			o.StorageType, strings.Join(known.AvailableStorageTypes.UnsortedList(), ", "),
		)
	}

	// Validate service registry
	if !known.AvailableServiceRegistry.Has(o.ServiceRegistry) {
		return fmt.Errorf(
			"unsupported service-registry %q; supported: %s",
			o.ServiceRegistry, strings.Join(known.AvailableServiceRegistry.UnsortedList(), ", "),
		)
	}

	// Validate app framework
	if !known.AvailableAppFrameworks.Has(o.AppFramework) {
		return fmt.Errorf(
			"unsupported app-framework %q; supported: %s",
			o.AppFramework, strings.Join(known.AvailableAppFrameworks.UnsortedList(), ", "),
		)
	}

	// Validate SDK type (empty means infer from web framework).
	if o.SDKType != "" && !known.AvailableSDKTypes.Has(o.SDKType) {
		return fmt.Errorf(
			"unsupported sdk-type %q; supported: %s",
			o.SDKType, strings.Join(known.AvailableSDKTypes.UnsortedList(), ", "),
		)
	}

	// Validate metadata
	return validateProject(o.project)
}

// Run generates project files and prints next steps.
func (o *WebServerOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)

	if err := generateProject(o.project, fm, false); err != nil {
		return err
	}

	// Copy third-party dependencies
	if err := copyThirdParty(fm, o.RootDir); err != nil {
		return err
	}

	// Generate CRUD resources from an OpenAPI spec, if provided.
	if o.OpenAPISpec != "" {
		apiCmd := NewCmdAPI(f, o.IOStreams)
		apiCmd.SetArgs([]string{
			"--root-dir", o.RootDir,
			"--binary-name", o.BinaryName,
			"--openapi-spec", o.OpenAPISpec,
			"--show-tips=false",
		})
		if err := apiCmd.Execute(); err != nil {
			return err
		}
	}

	if o.ShowTips {
		o.PrintGettingStarted()
	}
	return nil
}

// PrintGettingStarted prints follow-up commands to bootstrap the project.
func (o *WebServerOptions) PrintGettingStarted() {
	baseName := filepath.Base(o.project.M.WorkDir)
	ws := o.project.WebServers[0]

	fmt.Printf("\n%s WebServer project creation succeeded %s\n", emoji.CheckMarkButton, color.GreenString(baseName))
	fmt.Printf("%s Use the following command to start the project %s:\n\n", emoji.Parse(":computer:"), emoji.Parse(":point_down:"))

	fmt.Println(
		color.WhiteString("$ cd %s", o.RootDir),
		color.CyanString("# enter project directory"),
	)

	if o.project.Metadata.MakefileMode == known.MakefileModeNone {
		PrintClosingTips(o.project.M.ProjectName)
		return
	}

	fmt.Println(
		color.WhiteString("$ make deps"),
		color.CyanString("# (Optional, executed when dependencies missing) Install tools required by project."),
	)
	fmt.Println(
		color.WhiteString("$ go get cloud.google.com/go/compute@latest"),
		color.CyanString("# to resolve 'cloud.google.com/go/compute/metadata: ambiguous import'"),
	)
	fmt.Println(color.WhiteString("$ go get cloud.google.com/go/compute/metadata@latest"))
	fmt.Println(color.WhiteString("$ make protoc"), color.CyanString("# compile all protobuf files"))
	fmt.Println(color.WhiteString("$ go mod tidy"), color.CyanString("# tidy dependencies"))
	fmt.Println(color.WhiteString("$ go generate ./..."), color.CyanString("# run all go:generate directives"))

	fmt.Println(
		color.WhiteString("$ make build BINS=%s", ws.BinaryName),
		color.CyanString("# build %s", ws.BinaryName),
	)

	if ws.StorageType == known.StorageTypeMemory {
		fmt.Println(
			color.WhiteString("$ _output/platforms/%s/%s/%s", runtime.GOOS, runtime.GOARCH, ws.BinaryName),
			color.CyanString("# run the compiled server"),
		)
		if ws.WebFramework == known.WebFrameworkGin && ws.WithHealthz {
			fmt.Println(
				color.WhiteString("$ curl http://127.0.0.1:5555/healthz"),
				color.CyanString("# test with the health endpoint"),
			)
		}
	}

	fmt.Println(
		color.WhiteString("$ harness convention webserver"),
		color.CyanString("# review the web server architecture, handler, biz, store, model, and API conventions"),
	)

	PrintClosingTips(o.project.M.ProjectName)
}

// sortedJoin renders a validation set as a stable, comma-separated list for
// help text, so the documented values cannot drift from the accepted ones.
func sortedJoin(values []string) string {
	slices.Sort(values)
	return strings.Join(values, ", ")
}
