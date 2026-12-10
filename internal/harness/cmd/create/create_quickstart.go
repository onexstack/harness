package create

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fatih/color"
	"github.com/feizaonet/cobrax"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	//"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/helper"
	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/types"
	"code.feizaonet.com/ai/harness/internal/harness/validation"
)

// QuickstartOptions holds flags and runtime context for the 'create quickstart' command.
type QuickstartOptions struct {
	ProjectRootDir string
	Force          bool // --force (inherited from the create command)

	// Shared project metadata flags (author, email, deployment-method, etc.)
	metadata projectMetadataFlags

	// Quickstart-specific parameters
	ModuleName  string // Go module name
	ProjectName string // Project name

	AppPrefix       string   // eg: mb
	Kinds           []string // Resource kinds to generate (snake_case recommended)
	WebFramework    string   // Web framework to use
	WithUser        bool     // Include user management logic
	WithOtel        bool     // Enable OpenTelemetry
	WithWS          bool     // Enable websocket
	WithPreloader   bool     // Enable data pre-load
	Clients         []string
	ServiceRegistry string // Service registry type

	genericiooptions.IOStreams
}

var (
	quickstartLongDesc = templates.LongDesc(`
		Create a DEMO / EXAMPLE project for learning and exploration ONLY.

		⚠️  IMPORTANT: This command is NOT for real application development.
		It creates a pre-configured example blog project ("miniblog") with
		hardcoded demo resources. Use this ONLY when the user explicitly
		asks for a "demo", "example", "quickstart", or "learning" project.

		FOR REAL APPLICATIONS, use one of these instead:
		- create webserver   → REST API / web backend (e.g., "build a blog API",
		                        "create a user management system")
		- create mcpserver   → MCP tool server
		- create jobserver   → Async job / cron job worker
		- create mqserver    → Message queue consumer (Kafka)
		- create clitool     → Standalone CLI tool
		- create project -c config.yaml → Multi-service project from YAML config

		This command scaffolds a complete project structure with configurable
		options for web framework, deployment mode, and other common settings.`)

	quickstartExamples = templates.Examples(`
		# Create a quickstart project with default settings
		harness create quickstart ./my-demo

		# Create with custom module name and web framework
		harness create quickstart ./my-project \
		  --module-name github.com/myorg/myproject \
		  --web-framework grpc

		# Create with full customization
		harness create quickstart ./enterprise-api \
		  --module-name github.com/company/enterprise-api \
		  --project-name enterprise-api \
		  --author "孔令飞" \
		  --email colin404@foxmail.com \
		  --makefile-mode structured \
		  --deployment-mode kubernetes \
		  --registry-prefix docker.io/company \
		  --distroless-mode auto \
		  --app-prefix mb \
		  --kinds cron_job,job \
		  --web-framework gin \
		  --with-user \
		  --with-otel \
		  --service-registry polaris`)
)

// NewQuickstartOptions creates a default QuickstartOptions.
func NewQuickstartOptions(io genericiooptions.IOStreams) *QuickstartOptions {
	return &QuickstartOptions{
		ModuleName:  "",
		ProjectName: "miniblog",
		metadata: projectMetadataFlags{
			Author:           known.DefaultAuthor,
			Email:            known.DefaultEmail,
			DeploymentMethod: known.DeploymentModeKubernetes,
			MakefileMode:     known.MakefileModeUnstructured,
			DockerfileMode:   known.DockerfileModeCombined,
			DistrolessMode:   "auto",
		},
		AppPrefix: "mb",
		Kinds: []string{
			"post", "comment", "tag", "follow", "follower", "friend",
			"block", "like", "bookmark", "share", "report", "vote",
		},
		WebFramework:    "gin",
		WithUser:        false,
		WithOtel:        true,
		WithWS:          true,
		WithPreloader:   true,
		Clients:         []string{},
		ServiceRegistry: "none",
		IOStreams:       io,
	}
}

// NewCmdQuickstart builds the 'create quickstart' cobra command.
func NewCmdQuickstart(factory cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewQuickstartOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "quickstart [PROJECT_NAME]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a demo/example project for learning only (NOT for real applications)",
		Long:                  quickstartLongDesc,
		Example:               quickstartExamples,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.MaximumNArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationArgPrefix + "0": "Name of the quickstart project (default: 'miniblog').",
		},
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(factory, cmd, args))
			cmdutil.CheckErr(o.Validate(cmd, args))
			cmdutil.CheckErr(o.Run(factory, ioStreams, args))
		},
	}

	// Shared project metadata flags
	registerProjectMetadataFlags(cmd, &o.metadata)

	// Quickstart-specific flags
	cmd.Flags().StringVar(&o.ProjectName, "project-name", o.ProjectName, "Name of the quickstart project (default: 'miniblog').")
	cmd.Flags().StringVar(&o.ModuleName, "module-name", o.ModuleName, "Go module name for the project (default: github.com/onexstack/<project-name>).")
	cmd.Flags().StringVar(&o.AppPrefix, "app-prefix", o.AppPrefix, "Application binary name prefix (e.g., 'mb').")
	cmd.Flags().StringSliceVar(&o.Kinds, "kinds", o.Kinds, "Resource kinds to generate (snake_case, comma-separated).")
	cmd.Flags().StringVar(&o.WebFramework, "web-framework", o.WebFramework, "Web framework to use (gin, grpc).")
	cmd.Flags().BoolVar(&o.WithUser, "with-user", o.WithUser, "Include user authentication and authorization logic.")
	cmd.Flags().BoolVar(&o.WithOtel, "with-otel", o.WithOtel, "Enable OpenTelemetry tracing and metrics.")
	cmd.Flags().BoolVar(&o.WithWS, "with-ws", o.WithWS, "Enable WebSocket support.")
	cmd.Flags().BoolVar(&o.WithPreloader, "with-preloader", o.WithPreloader, "Enable data preloading on startup.")
	cmd.Flags().StringSliceVar(&o.Clients, "clients", o.Clients, "Typed client set names to generate (e.g., fake, oss).")
	cmd.Flags().StringVar(&o.ServiceRegistry, "service-registry", o.ServiceRegistry, "Service registry type (none, polaris).")

	// Enum value shell completion.
	cmdutil.RegisterEnumCompletion(cmd, "web-framework", []string{known.WebFrameworkGin, known.WebFrameworkGRPC})
	cmdutil.RegisterEnumCompletion(cmd, "service-registry", known.AvailableServiceRegistry.UnsortedList())

	return cmd
}

// Complete resolves working directory and builds project configuration.
func (o *QuickstartOptions) Complete(factory cmdutil.Factory, cmd *cobra.Command, args []string) error {
	if cmd != nil {
		o.Force, _ = cmd.Flags().GetBool("force")
	}

	// A positional argument overrides the default project name. It may be a
	// relative or absolute path: the generator always receives an absolute
	// directory, and the project name is the path's base element (an absolute
	// path used verbatim produced names like "github.com/onexstack//tmp/x").
	if len(args) == 1 {
		projectPath := strings.TrimPrefix(args[0], "./")
		abs, err := filepath.Abs(projectPath)
		if err != nil {
			return fmt.Errorf("resolve project directory: %w", err)
		}
		o.ProjectRootDir = abs
		o.ProjectName = filepath.Base(abs)
	} else {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		o.ProjectRootDir = filepath.Join(wd, o.ProjectName)
	}

	if o.ModuleName == "" {
		o.ModuleName = "github.com/onexstack/" + o.ProjectName
	}

	// Set default registry prefix if not provided
	if o.metadata.RegistryPrefix == "" {
		o.metadata.RegistryPrefix = fmt.Sprintf("docker.io/%s", o.ProjectName)
	}

	return nil
}

// Validate checks required inputs and validates configuration options.
func (o *QuickstartOptions) Validate(cmd *cobra.Command, args []string) error {
	if len(o.Kinds) == 0 {
		return fmt.Errorf("--kinds must not be empty")
	}
	for _, kind := range o.Kinds {
		if err := validation.ValidateKind(kind); err != nil {
			return err
		}
	}
	return nil
}

// Run generates the quickstart project files and prints next steps.
func (o *QuickstartOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, args []string) error {

	fmt.Printf("\n🍺 Creating quickstart project %s...\n", color.GreenString(o.ProjectName))
	projectString, err := helper.NewFileSystem("/").Content("project.yaml")
	if err != nil {
		return fmt.Errorf("project template not found: %w", err)
	}

	// Create a reader and parse the YAML.
	reader := strings.NewReader(projectString)
	proj, err := DecodeProjectYAML(reader, true)
	if err != nil {
		return fmt.Errorf("decode project template: %w", err)
	}

	modifiedProject := o.applyQuickstartOptions(proj)

	yamlString, err := projectToYAMLString(modifiedProject)
	if err != nil {
		return fmt.Errorf("convert project to yaml: %w", err)
	}

	encodedString := base64.StdEncoding.EncodeToString([]byte(yamlString))

	projectArgs := []string{o.ProjectRootDir, "--config-base64", encodedString, "--show-tips=false"}
	projectCmd := NewCmdProject(f, ioStreams)
	if o.Force {
		addLocalForceFlag(projectCmd)
		projectArgs = append(projectArgs, "--force")
	}
	projectCmd.SetArgs(projectArgs)

	// Execute the command.
	if err := projectCmd.Execute(); err != nil {
		return fmt.Errorf("execute project command: %w", err)
	}

	commonArgs := []string{
		"--root-dir", o.ProjectRootDir,
		"--kinds", strings.Join(o.Kinds, ","),
		"--show-tips=false",
	}
	if o.Force {
		commonArgs = append(commonArgs, "--force")
	}
	// Add the API interface.
	apiCmd := NewCmdAPI(f, ioStreams)
	if o.Force {
		addLocalForceFlag(apiCmd)
	}
	apiCmd.SetArgs(commonArgs)
	if err := apiCmd.Execute(); err != nil {
		return fmt.Errorf("execute api command: %w", err)
	}

	// Add the asynchronous job.
	jobCmd := NewCmdJob(f, ioStreams)
	if o.Force {
		addLocalForceFlag(jobCmd)
	}
	jobCmd.SetArgs(commonArgs)
	if err := jobCmd.Execute(); err != nil {
		return fmt.Errorf("execute job command: %w", err)
	}

	// Add the message queue.
	mqCmd := NewCmdMQ(f, ioStreams)
	if o.Force {
		addLocalForceFlag(mqCmd)
	}
	mqCmd.SetArgs(commonArgs)
	if err := mqCmd.Execute(); err != nil {
		return fmt.Errorf("execute message queue command: %w", err)
	}

	cmdCmd := NewCmdCmd(f, ioStreams)
	if o.Force {
		addLocalForceFlag(cmdCmd)
	}
	cmdCmd.SetArgs(commonArgs)
	if err := cmdCmd.Execute(); err != nil {
		return fmt.Errorf("execute cmd command: %w", err)
	}

	projectOptions := NewProjectOptions(ioStreams)
	projectOptions.ConfigBase64 = encodedString
	if err := projectOptions.Complete(f, nil, []string{o.ProjectRootDir}); err != nil {
		return fmt.Errorf("complete project options: %w", err)
	}
	projectOptions.PrintGettingStarted()
	return nil
}

// addLocalForceFlag defines --force on a command that quickstart executes
// standalone. Those commands inherit --force from the create parent only when
// they run inside the command tree; executed directly their flag set does not
// contain it, and passing "--force" fails with "unknown flag".
func addLocalForceFlag(cmd *cobra.Command) {
	if cmd.Flags().Lookup("force") == nil {
		cmd.Flags().BoolP("force", "f", true, "Force overwriting of existing files")
	}
}

// BuildProject constructs a project configuration from command-line options.
func (o *QuickstartOptions) BuildProject() *types.Project {
	return nil
}

// applyQuickstartOptions modifies the project configuration according to the quickstart command-line options.
func (o *QuickstartOptions) applyQuickstartOptions(project *types.Project) *types.Project {
	// Modify the metadata configuration.
	project.Metadata.ModulePath = o.ModuleName

	if o.metadata.Author != "" {
		project.Metadata.Author = o.metadata.Author
	}
	if o.metadata.Email != "" {
		project.Metadata.Email = o.metadata.Email
	}
	if o.metadata.MakefileMode != "" {
		project.Metadata.MakefileMode = o.metadata.MakefileMode
	}
	if o.metadata.DeploymentMethod != "" {
		project.Metadata.DeploymentMethod = o.metadata.DeploymentMethod
	}
	if o.metadata.RegistryPrefix != "" {
		project.Metadata.Image.RegistryPrefix = o.metadata.RegistryPrefix
	}
	project.Metadata.Image.DockerfileMode = o.metadata.DockerfileMode
	project.Metadata.Image.DistrolessMode = o.metadata.DistrolessMode

	// Modify the WebServers configuration.
	for i := range project.WebServers {
		binaryName := project.WebServers[i].BinaryName
		if o.AppPrefix != "" {
			binaryName = o.AppPrefix + "-apiserver"
		}
		if len(project.WebServers) > 1 {
			binaryName = fmt.Sprintf("%s%d", binaryName, i)
		}
		project.WebServers[i].BinaryName = binaryName

		if o.WebFramework != "" {
			project.WebServers[i].WebFramework = o.WebFramework
		}
		project.WebServers[i].WithUser = o.WithUser
		project.WebServers[i].WithOTel = o.WithOtel
		project.WebServers[i].WithWS = o.WithWS
		project.WebServers[i].WithPreloader = o.WithPreloader
		project.WebServers[i].Clients = o.Clients
		if o.ServiceRegistry != "" {
			project.WebServers[i].ServiceRegistry = o.ServiceRegistry
		}
	}

	// Modify the JobServers configuration.
	for i := range project.JobServers {
		binaryName := project.JobServers[i].BinaryName
		if o.AppPrefix != "" {
			binaryName = o.AppPrefix + "-jobserver"
		}
		if len(project.JobServers) > 1 {
			binaryName = fmt.Sprintf("%s%d", binaryName, i)
		}
		project.JobServers[i].BinaryName = binaryName

		project.JobServers[i].WithOTel = o.WithOtel
		project.JobServers[i].WithPreloader = o.WithPreloader
		project.JobServers[i].Clients = o.Clients
	}

	// Modify the MQServers configuration.
	for i := range project.MQServers {
		binaryName := project.MQServers[i].BinaryName
		if o.AppPrefix != "" {
			binaryName = o.AppPrefix + "-mqserver"
		}
		if len(project.MQServers) > 1 {
			binaryName = fmt.Sprintf("%s%d", binaryName, i)
		}
		project.MQServers[i].BinaryName = binaryName

		project.MQServers[i].WithOTel = o.WithOtel
		project.MQServers[i].WithPreloader = o.WithPreloader
		project.MQServers[i].Clients = o.Clients
	}

	// Modify the MCPServers configuration.
	// Without this loop --app-prefix silently leaves the MCP server on the
	// template's "mb-" prefix while every other component is renamed.
	for i := range project.MCPServers {
		binaryName := project.MCPServers[i].BinaryName
		if o.AppPrefix != "" {
			binaryName = o.AppPrefix + "-mcpserver"
		}
		if len(project.MCPServers) > 1 {
			binaryName = fmt.Sprintf("%s%d", binaryName, i)
		}
		project.MCPServers[i].BinaryName = binaryName

		project.MCPServers[i].WithOTel = o.WithOtel
		project.MCPServers[i].WithPreloader = o.WithPreloader
		project.MCPServers[i].Clients = o.Clients
	}

	// Modify the CLITools configuration.
	for i := range project.CLITools {
		binaryName := project.CLITools[i].BinaryName
		if o.AppPrefix != "" {
			binaryName = o.AppPrefix + "ctl"
		}
		if len(project.CLITools) > 1 {
			binaryName = fmt.Sprintf("%s%d", binaryName, i)
		}
		project.CLITools[i].BinaryName = binaryName

		project.CLITools[i].Clients = o.Clients
	}

	return project
}

// projectToYAMLString converts the project configuration to a YAML string.
func projectToYAMLString(project *types.Project) (string, error) {
	var buf bytes.Buffer
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2) // Use an indentation of two spaces.

	if err := encoder.Encode(project); err != nil {
		return "", fmt.Errorf("encode project to yaml: %w", err)
	}

	if err := encoder.Close(); err != nil {
		return "", fmt.Errorf("close yaml encoder: %w", err)
	}

	return buf.String(), nil
}
