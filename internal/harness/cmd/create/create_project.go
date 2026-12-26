package create

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/enescakir/emoji"
	"github.com/fatih/color"
	"github.com/feizaonet/cobrax"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	stringsutil "github.com/onexstack/onexstack/pkg/util/strings"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/helper"
	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/types"
	"code.feizaonet.com/ai/harness/internal/harness/validation"
)

// ProjectOptions contains flags and runtime state for the 'create project' command.
type ProjectOptions struct {
	RootDir string
	Config  string
	// Hidden flag for base64 encoded project config
	ConfigBase64 string
	ShowTips     bool // Print getting-started hints
	Force        bool // Force overwriting of existing files

	Project *types.Project

	genericiooptions.IOStreams
}

var (
	projectLongDesc = templates.LongDesc(`
		Create a project from a YAML configuration file (onexstack.yaml).

		⚠️  Reads onexstack.yaml from the target directory when --config is
		omitted, falling back to an existing PROJECT file. If you have neither,
		DO NOT use this command. Instead, use the single-service commands.

		USE create project WHEN:
		- You have a prepared onexstack.yaml configuration file
		- You need to generate multiple services at once
		  (e.g., a web server + job server + MQ server in one project)
		- You're working from an existing project definition file (PROJECT)

		DO NOT USE create project WHEN:
		- You don't have a YAML config → use create webserver/mcpserver/etc.
		- User asks to "build an X system" → use create webserver
		- User wants a quick demo/example → use create quickstart

		This command scaffolds a project structure, generates boilerplate files,
		and prepares build and run artifacts.
	`)

	projectExamples = templates.Examples(`
	  # Generate a project using a config file
	  harness create project ./my-project --config ./onexstack.yaml

	  # Generate a project in the current directory; uses ./onexstack.yaml,
	  # or ./PROJECT when only that file exists
	  harness create project .
	`)
)

// NewProjectOptions returns a new ProjectOptions with default IO streams.
func NewProjectOptions(ioStreams genericiooptions.IOStreams) *ProjectOptions {
	return &ProjectOptions{IOStreams: ioStreams, ShowTips: true}
}

// NewCmdProject returns the 'create project' command definition.
func NewCmdProject(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewProjectOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "project [DIR]",
		Aliases:               []string{"proj"},
		Short:                 "Create a new project from a YAML config file (onexstack.yaml or PROJECT)",
		Long:                  projectLongDesc,
		Example:               projectExamples,
		DisableFlagsInUseLine: true,
		TraverseChildren:      true,
		SilenceUsage:          true,
		SilenceErrors:         true,
		// DIR is optional: defaults to current working directory.
		Args: cobra.MaximumNArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationArgPrefix + "0": "Target directory for the new project. Defaults to the current working directory if not specified.",
		},
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, cmd, args))
			cmdutil.CheckErr(o.Validate(cmd, args))
			cmdutil.CheckErr(o.Run(f, o.IOStreams, args))
		},
	}

	cmd.Flags().StringVarP(&o.Config, "config", "c", o.Config,
		"Path to project config file (default: onexstack.yaml in DIR, falling back to PROJECT)")

	// Add hidden flags
	cmd.Flags().StringVar(&o.ConfigBase64, "config-base64", "", "Base64 encoded project configuration (hidden flag)")
	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")
	_ = cmd.Flags().MarkHidden("config-base64")

	return cmd
}

// Complete resolves input arguments and loads project metadata.
func (o *ProjectOptions) Complete(_ cmdutil.Factory, cmd *cobra.Command, args []string) error {
	// Read persistent flags from the parent 'create' command. When invoked
	// programmatically (e.g. from quickstart), cmd may be nil.
	if cmd != nil {
		o.Force, _ = cmd.Flags().GetBool("force")
	}

	// Resolve root directory (explicit arg or current working directory)
	o.RootDir, _ = os.Getwd()
	if len(args) == 1 {
		abs, err := filepath.Abs(args[0])
		if err != nil {
			return fmt.Errorf("resolve directory: %w", err)
		}
		o.RootDir = abs
	}

	// Default config path if not provided (after RootDir is known).
	// --config-base64 takes priority and needs no file.
	// harness:ignore code-quality-r04: a blank config path selects the default
	if strings.TrimSpace(o.Config) == "" && o.ConfigBase64 == "" {
		config, err := resolveDefaultProjectConfig(o.RootDir)
		if err != nil {
			return err
		}
		o.Config = config
	}

	var proj *types.Project
	var err error

	// Check if base64 config is provided (priority over file config)
	if o.ConfigBase64 != "" {
		proj, err = LoadProjectFromBase64(o.ConfigBase64)
	} else {
		// Load project configuration from file
		proj, err = LoadProjectFromFile(o.Config)
	}
	if err != nil {
		return fmt.Errorf("failed to read project configuration: %w", err)
	}

	// Fill generated data and complete every service type.
	o.Project = buildCompleteProject(correctProjectConfig(proj), o.RootDir)

	return nil
}

const defaultProjectConfigName = "onexstack.yaml"

// resolveDefaultProjectConfig picks the file used when --config is omitted.
// onexstack.yaml is the documented input; PROJECT is the state file written by
// the single-service create commands and stays the fallback so `create project .`
// keeps working on an existing project.
func resolveDefaultProjectConfig(rootDir string) (string, error) {
	yamlPath := filepath.Join(rootDir, defaultProjectConfigName)
	ok, err := regularFileExists(yamlPath)
	if err != nil {
		return "", fmt.Errorf("inspect %s: %w", yamlPath, err)
	}
	if ok {
		return yamlPath, nil
	}

	projectPath := filepath.Join(rootDir, known.ProjectFileName)
	ok, err = regularFileExists(projectPath)
	if err != nil {
		return "", fmt.Errorf("inspect %s: %w", projectPath, err)
	}
	if ok {
		return projectPath, nil
	}

	return "", fmt.Errorf(
		"no project config found in %s: expected %s or %s (use --config to choose another file)",
		rootDir, defaultProjectConfigName, known.ProjectFileName,
	)
}

// regularFileExists reports whether path names an existing regular file. A
// directory with a matching name is not a usable config file.
func regularFileExists(path string) (bool, error) {
	info, err := os.Stat(path)
	if err == nil {
		return !info.IsDir(), nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// Validate ensures options and loaded project are consistent.
func (o *ProjectOptions) Validate(_ *cobra.Command, _ []string) error {
	// Validate the effective module path and project-level metadata.
	if err := validateProject(o.Project); err != nil {
		return err
	}

	// Validate web frameworks and storage types (per web server)
	for _, ws := range o.Project.WebServers {
		// Web framework
		wf := ws.WebFramework
		if !known.AvailableWebFrameworks.Has(wf) {
			return fmt.Errorf(
				"web server %q: unsupported webFramework %q; supported: %s",
				ws.Name, wf, strings.Join(known.AvailableWebFrameworks.UnsortedList(), ", "),
			)
		}

		// Storage type
		st := ws.StorageType
		if !known.AvailableStorageTypes.Has(st) {
			return fmt.Errorf(
				"web server %q: unsupported storageType %q; supported: %s",
				ws.Name, st, strings.Join(known.AvailableStorageTypes.UnsortedList(), ", "),
			)
		}

		// Service registry type
		sr := ws.ServiceRegistry
		if !known.AvailableServiceRegistry.Has(sr) {
			return fmt.Errorf(
				"web server %q: unsupported serviceRegistry %q; supported: %s",
				ws.Name, st, strings.Join(known.AvailableServiceRegistry.UnsortedList(), ", "),
			)
		}

		// App framework
		af := ws.AppFramework
		if !known.AvailableAppFrameworks.Has(af) {
			return fmt.Errorf(
				"web server %q: unsupported appFramework %q; supported: %s",
				ws.Name, af, strings.Join(known.AvailableAppFrameworks.UnsortedList(), ", "),
			)
		}

		// SDK type (empty means infer from web framework).
		if sdk := ws.SDKType; sdk != "" && !known.AvailableSDKTypes.Has(sdk) {
			return fmt.Errorf(
				"web server %q: unsupported sdkType %q; supported: %s",
				ws.Name, sdk, strings.Join(known.AvailableSDKTypes.UnsortedList(), ", "),
			)
		}
	}

	// Validate mq frameworks and storage types (per mq server)
	for _, mq := range o.Project.MQServers {
		// MQ framework
		if !known.AvailableMQFrameworks.Has(mq.MQFramework) {
			return fmt.Errorf(
				"mq server %q: unsupported MQFramework %q; supported: %s",
				mq.Name, mq.MQFramework, strings.Join(known.AvailableMQFrameworks.UnsortedList(), ", "),
			)
		}

		// Storage type
		st := mq.StorageType
		if !known.AvailableStorageTypes.Has(st) {
			return fmt.Errorf(
				"mq server %q: unsupported storageType %q; supported: %s",
				mq.Name, st, strings.Join(known.AvailableStorageTypes.UnsortedList(), ", "),
			)
		}

		// App framework
		af := mq.AppFramework
		if !known.AvailableAppFrameworks.Has(af) {
			return fmt.Errorf(
				"mq server %q: unsupported appFramework %q; supported: %s",
				mq.Name, af, strings.Join(known.AvailableAppFrameworks.UnsortedList(), ", "),
			)
		}
	}

	// Validate storage types.
	for _, job := range o.Project.JobServers {
		// Storage type
		st := job.StorageType
		if !known.AvailableStorageTypes.Has(st) {
			return fmt.Errorf(
				"job server %q: unsupported storageType %q; supported: %s",
				job.Name, st, strings.Join(known.AvailableStorageTypes.UnsortedList(), ", "),
			)
		}

		// App framework
		af := job.AppFramework
		if !known.AvailableAppFrameworks.Has(af) {
			return fmt.Errorf(
				"job server %q: unsupported appFramework %q; supported: %s",
				job.Name, af, strings.Join(known.AvailableAppFrameworks.UnsortedList(), ", "),
			)
		}
	}

	// Validate MCP storage types.
	for _, mcp := range o.Project.MCPServers {
		st := mcp.StorageType
		if !known.AvailableStorageTypes.Has(st) {
			return fmt.Errorf(
				"mcp server %q: unsupported storageType %q; supported: %s",
				mcp.Name, st, strings.Join(known.AvailableStorageTypes.UnsortedList(), ", "),
			)
		}

		// App framework
		af := mcp.AppFramework
		if !known.AvailableAppFrameworks.Has(af) {
			return fmt.Errorf(
				"mcp server %q: unsupported appFramework %q; supported: %s",
				mcp.Name, af, strings.Join(known.AvailableAppFrameworks.UnsortedList(), ", "),
			)
		}
	}

	return nil
}

// Run generates the project files and prints next steps.
func (o *ProjectOptions) Run(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)

	if err := o.Generate(f, fm); err != nil {
		return err
	}

	// Copy third-party dependencies
	fs := helper.NewFileSystem("/")
	if err := fm.CopyFiles(filepath.Join(fs.BasePath, "/project/third_party"), filepath.Join(o.RootDir, "third_party")); err != nil {
		return fmt.Errorf("copy third_party: %w", err)
	}

	if o.ShowTips {
		o.PrintGettingStarted()
	}
	return nil
}

// PrintGettingStarted prints follow-up commands to bootstrap the project.
func (o *ProjectOptions) PrintGettingStarted() {
	baseName := filepath.Base(o.Project.M.WorkDir)

	fmt.Printf("\n%s Project creation succeeded %s\n", emoji.CheckMarkButton, color.GreenString(baseName))
	fmt.Printf("%s Use the following command to start the project %s:\n\n", emoji.Parse(":computer:"), emoji.Parse(":point_down:"))

	fmt.Println(
		color.WhiteString("$ cd %s", o.Project.M.WorkDir),
		color.CyanString("# enter project directory"),
	)

	if o.Project.Metadata.MakefileMode == known.MakefileModeNone {
		PrintClosingTips(o.Project.M.ProjectName)
		return
	}

	fmt.Println(
		color.WhiteString("$ make deps"),
		color.CyanString("# (Optional, executed when dependencies missing) Install tools required by project."),
	)

	fmt.Println(
		color.WhiteString("$ go get cloud.google.com/go/compute@latest"),
		color.CyanString("# to resolve `cloud.google.com/go/compute/metadata: ambiguous import`"),
	)
	fmt.Println(color.WhiteString("$ go get cloud.google.com/go/compute/metadata@latest"))
	fmt.Println(color.WhiteString("$ make protoc"), color.CyanString("# compile all protobuf files"))

	fmt.Println(color.WhiteString("$ go mod tidy"), color.CyanString("# tidy dependencies"))
	fmt.Println(color.WhiteString("$ go generate ./..."), color.CyanString("# run all go:generate directives"))

	if len(o.Project.WebServers) == 1 && len(o.Project.JobServers) == 0 && len(o.Project.MQServers) == 0 && len(o.Project.CLITools) == 0 {
		ws := o.Project.WebServers[0]
		if o.Project.Metadata.MakefileMode != known.MakefileModeNone {
			fmt.Println(
				color.WhiteString("$ make build BINS=%s", ws.BinaryName),
				color.CyanString("# build %s", ws.BinaryName),
			)
		}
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
			if ws.WebFramework == known.WebFrameworkGRPC {
				if ws.WithUser {
					fmt.Println(
						color.WhiteString("$ go run examples/client/user/main.go"),
						color.CyanString("# run user client to test the API"),
					)
				} else if ws.WithHealthz {
					fmt.Println(
						color.WhiteString("$ go run examples/client/health/main.go"),
						color.CyanString("# run health client to test the API"),
					)
				}
			}
		}
	} else {
		fmt.Println(
			color.WhiteString("$ make build"),
			color.CyanString("# Build all available binaries"),
		)
	}

	PrintClosingTips(o.Project.M.ProjectName)
}

// Generate creates project-level files and per-component code based on templates.
func (o *ProjectOptions) Generate(f cmdutil.Factory, fm *file.FileManager) error {
	return generateProject(o.Project, fm, o.Force)
}

// correctProjectConfig fixes inconsistent project configuration.
func correctProjectConfig(proj *types.Project) *types.Project {
	if proj.Metadata.DeploymentMethod == "" {
		proj.Metadata.DeploymentMethod = known.DeploymentModeDocker
	}
	if proj.Metadata.MakefileMode == "" {
		proj.Metadata.MakefileMode = known.MakefileModeUnstructured
	}
	if proj.Metadata.ShortDescription == "" {
		proj.Metadata.ShortDescription = "TODO: Update the short description of the binary file."
	}
	if proj.Metadata.LongMessage == "" {
		proj.Metadata.LongMessage = "TODO: Update the detailed description of the binary file."
	}
	if proj.Metadata.Image.RegistryPrefix == "" {
		proj.Metadata.Image.RegistryPrefix = "docker.io/_undefined"
	}
	if proj.Metadata.Image.DockerfileMode == "" {
		proj.Metadata.Image.DockerfileMode = known.DockerfileModeCombined
	}

	for _, ws := range proj.WebServers {
		if ws.WebFramework == "" {
			ws.WebFramework = known.WebFrameworkGin
		}
		if ws.StorageType == "" {
			ws.StorageType = known.StorageTypeMemory
		}
		if ws.StorageType == known.StorageTypeMySQL {
			ws.StorageType = known.StorageTypeMariaDB
		}
		if !known.IsRPCWebFramework(ws.WebFramework) {
			ws.GRPCServiceName = ""
		}
		if ws.ServiceRegistry == "" {
			ws.ServiceRegistry = known.ServiceRegistryNone
		}
		if ws.WebFramework != known.WebFrameworkGin {
			ws.WithWS = false
		}
	}

	for _, mq := range proj.MQServers {
		if mq.StorageType == "" {
			mq.StorageType = known.StorageTypeMemory
		}
		if mq.StorageType == known.StorageTypeMySQL {
			mq.StorageType = known.StorageTypeMariaDB
		}
	}

	for _, job := range proj.JobServers {
		if job.StorageType == "" {
			job.StorageType = known.StorageTypeMemory
		}
		if job.StorageType == known.StorageTypeMySQL {
			job.StorageType = known.StorageTypeMariaDB
		}
	}

	for _, mcp := range proj.MCPServers {
		if mcp.StorageType == "" {
			mcp.StorageType = known.StorageTypeMemory
		}
		if mcp.StorageType == known.StorageTypeMySQL {
			mcp.StorageType = known.StorageTypeMariaDB
		}
	}

	for _, ds := range proj.DeclServers {
		if ds.Domain == "" {
			ds.Domain = "onex.io"
		}
		if ds.APIVersion == "" {
			ds.APIVersion = "v1beta1"
		}
	}

	for _, cm := range proj.ControllerManagers {
		if cm.Domain == "" {
			cm.Domain = "onex.io"
		}
		if cm.APIVersion == "" {
			cm.APIVersion = "v1beta1"
		}
	}

	for _, op := range proj.Operators {
		if op.Domain == "" {
			op.Domain = "onex.io"
		}
		if op.APIVersion == "" {
			op.APIVersion = "v1beta1"
		}
	}

	return proj
}

// validateMetadata validate metadata.
// validateProject rejects an invalid effective module path before any file is
// written. buildCompleteProject has already derived that path from
// --module-path or the working directory.
func validateProject(proj *types.Project) error {
	if proj == nil {
		return errors.New("project configuration is missing")
	}
	if modulePath := proj.M.ModuleName; modulePath != "" {
		if err := validation.ValidateModulePath(modulePath); err != nil {
			return fmt.Errorf("invalid module path %q: %w", modulePath, err)
		}
	}
	return validateMetadata(proj.Metadata)
}

func validateMetadata(md *types.Metadata) error {
	// Validate deployment mode (project-level)
	dep := md.DeploymentMethod
	if !known.AvailableDeploymentModes.Has(dep) {
		return fmt.Errorf(
			"unsupported metadata.deploymentMode %q; supported: %s",
			dep, strings.Join(known.AvailableDeploymentModes.UnsortedList(), ", "),
		)
	}

	// If use cloud-native deploy method, need to generate Dockerfile.
	if stringsutil.StringIn(md.DeploymentMethod, []string{known.DeploymentModeDocker, known.DeploymentModeKubernetes}) {
		if err := validateImageConfig(md.Image); err != nil {
			return err
		}
	}

	// Validate makefile mode (project-level)
	if !known.AvailableMakefileModes.Has(md.MakefileMode) {
		return fmt.Errorf(
			"unsupported metadata.makefileMode %q; supported: %s",
			md.MakefileMode,
			strings.Join(known.AvailableMakefileModes.UnsortedList(), ", "),
		)
	}

	if md.MakefileMode == known.MakefileModeNone {
		fmt.Println(color.YellowString("Warning! If `makefileMode` is set to none, you must manually execute commands to build the source code."))
	}

	return nil
}

func validateImageConfig(image types.ImageConfig) error {
	// Validate dockerfile mode (project-level)
	if !known.AvailableDockerfileModes.Has(image.DockerfileMode) {
		return fmt.Errorf(
			"unsupported metadata.image.dockerfileMode %q; supported: %s",
			image.DockerfileMode, strings.Join(known.AvailableDockerfileModes.UnsortedList(), ", "),
		)
	}

	if !known.AvailableDistrolessModes.Has(image.DistrolessMode) {
		return fmt.Errorf(
			"unsupported metadata.image.distrolessMode %q; supported: %s",
			image.DistrolessMode, strings.Join(known.AvailableDistrolessModes.UnsortedList(), ", "),
		)
	}

	return nil
}
