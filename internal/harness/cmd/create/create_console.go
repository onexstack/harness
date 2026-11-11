package create

import (
	"fmt"
	"path/filepath"
	"regexp"

	"github.com/enescakir/emoji"
	"github.com/fatih/color"
	"github.com/feizaonet/cobrax"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
)

// namePattern matches a valid project/sub-app name: lowercase letters, digits
// and hyphens, starting with a letter (aligned with nexus's app-name rule).
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ConsoleOptions holds flags and runtime state for the 'create console' command.
type ConsoleOptions struct {
	RootDir  string
	Force    bool
	ShowTips bool

	Name        string // --name (project name, defaults to target dir basename)
	Description string // --description
	Port        int    // --port (main app port)

	data *consoleData
	genericiooptions.IOStreams
}

var (
	consoleLongDesc = templates.LongDesc(`
		Create a modern Web frontend project.

		USE THIS when the user asks to:
		- Build a Web frontend / console / admin dashboard
		- Create a micro-frontend host (base) application
		- Scaffold a pnpm + Turborepo monorepo for the web

		This command scaffolds a complete micro-frontend monorepo based on
		React 19 + Rsbuild + Wujie + Ant Design 6 + Zustand + React Router 7:

		  apps/main            → the Wujie host application (base)
		  packages/*           → shared packages (app-config / ui / auth / mock /
		                          utils / sub-app-runtime / api-client)

		No YAML config file is needed — all configuration is done via flags.

		DO NOT use this for:
		- REST API / web backend     → use create webserver
		- MCP tool servers           → use create mcpserver
		- Adding a sub-app later     → use create micro
	`)

	consoleExamples = templates.Examples(`
		# Create a Web frontend console project with default settings
		harness create console ./my-console

		# Create with a custom name, description and main-app port
		harness create console ./my-console \
		  --name my-console \
		  --description "My platform console" \
		  --port 3000
	`)
)

// NewConsoleOptions returns default options for create console.
func NewConsoleOptions(ioStreams genericiooptions.IOStreams) *ConsoleOptions {
	return &ConsoleOptions{
		ShowTips:    true,
		Description: "A modern web frontend micro-frontend monorepo",
		Port:        3000,
		IOStreams:   ioStreams,
	}
}

// NewCmdConsole builds the 'create console' cobra command.
func NewCmdConsole(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewConsoleOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "console [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a modern Web frontend project",
		Long:                  consoleLongDesc,
		Example:               consoleExamples,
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

	cmd.Flags().StringVar(&o.Name, "name", o.Name, "Project name (default: target directory basename). Used for the root package.json name.")
	cmd.Flags().StringVar(&o.Description, "description", o.Description, "Project description.")
	cmd.Flags().IntVar(&o.Port, "port", o.Port, "Main application dev-server port.")

	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves the target directory and builds the render data.
func (o *ConsoleOptions) Complete(_ cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	if o.Name == "" {
		o.Name = filepath.Base(o.RootDir)
	}

	o.data = &consoleData{
		Name:        o.Name,
		TitleCase:   toTitleCase(o.Name),
		Description: o.Description,
	}
	return nil
}

// Validate checks required inputs.
func (o *ConsoleOptions) Validate(_ *cobra.Command, _ []string) error {
	if !namePattern.MatchString(o.Name) {
		return fmt.Errorf("--name %q is invalid: must contain only lowercase letters, digits and hyphens, and start with a letter", o.Name)
	}
	if o.Port < 1024 || o.Port > 65535 {
		return fmt.Errorf("--port must be in range 1024-65535")
	}
	return nil
}

// Run renders the console workspace and prints next steps.
func (o *ConsoleOptions) Run(_ cmdutil.Factory, _ genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	if err := renderFrontendDir(fm, "/console/workspace", o.RootDir, o.data.placeholders()); err != nil {
		return err
	}

	// The asset generator skips dot-prefixed files, so write them explicitly.
	for name, content := range consoleDotfiles() {
		if err := fm.WriteFile(filepath.Join(o.RootDir, name), []byte(content)); err != nil {
			return err
		}
	}

	if o.ShowTips {
		fmt.Printf("\n%s Console project creation succeeded %s\n", emoji.CheckMarkButton, color.GreenString(o.Name))
		fmt.Printf("%s Use the following command to start the project %s:\n\n", emoji.Parse(":computer:"), emoji.Parse(":point_down:"))
		fmt.Println(color.WhiteString("$ cd %s", o.RootDir), color.CyanString("# enter project directory"))
		fmt.Println(color.WhiteString("$ nvm use 24"), color.CyanString("# switch to Node 24 (required)"))
		fmt.Println(color.WhiteString("$ pnpm install"), color.CyanString("# install dependencies"))
		fmt.Println(color.WhiteString("$ pnpm dev"), color.CyanString("# start all apps (main on port %d)", o.Port))
		PrintClosingTips(o.Name)
	}
	return nil
}
