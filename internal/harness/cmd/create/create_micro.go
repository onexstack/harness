package create

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/enescakir/emoji"
	"github.com/fatih/color"
	"github.com/feizaonet/cobrax"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
)

// MicroOptions holds flags and runtime state for the 'create micro' command.
type MicroOptions struct {
	RootDir  string
	Force    bool
	ShowTips bool

	Name        string // --name (REQUIRED, kebab-case)
	Port        int    // --port (sub-app dev-server port)
	Title       string // --title (registration title, defaults to name)
	Description string // --description
	Category    string // --category (main-app category key)
	SubCategory string // --sub-category (main-app sub-category key)

	data *microAppData
	genericiooptions.IOStreams
}

var (
	microLongDesc = templates.LongDesc(`
		Create a micro-frontend sub-application for an existing Web console project.

		USE THIS when the user asks to:
		- Add a new sub-application to an existing console (created by create console)
		- Extend a micro-frontend host with another independently-deployable app

		This command scaffolds a new app under apps/<name> (React 19 + Rsbuild +
		Wujie + Ant Design 6), driven by @nexus/sub-app-runtime, and automatically
		registers it in apps/main/src/hooks/useSubAppConfig.ts.

		PREREQUISITE: the target directory must be a console project (it must
		contain pnpm-workspace.yaml and apps/main). Run create console first if
		it is not.
	`)

	microExamples = templates.Examples(`
		# Create a sub-application inside the current console project
		harness create micro --name user-center --port 3002

		# Create inside a specific console project directory
		harness create micro ./my-console --name user-center --port 3002 \
		  --title "用户中心" --category platform --sub-category app
	`)
)

// NewMicroOptions returns default options for create micro.
func NewMicroOptions(ioStreams genericiooptions.IOStreams) *MicroOptions {
	return &MicroOptions{
		ShowTips:    true,
		Port:        3001,
		Description: "A new sub application",
		Category:    "platform",
		SubCategory: "app",
		IOStreams:   ioStreams,
	}
}

// NewCmdMicro builds the 'create micro' cobra command.
func NewCmdMicro(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewMicroOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "micro [DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a micro-frontend sub-application for an existing Web console project",
		Long:                  microLongDesc,
		Example:               microExamples,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.MaximumNArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationArgPrefix + "0": "Console project root directory. Defaults to the current working directory if not specified.",
		},
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, cmd, args))
			cmdutil.CheckErr(o.Validate(cmd, args))
			cmdutil.CheckErr(o.Run(f, o.IOStreams, args))
		},
	}

	cmd.Flags().StringVar(&o.Name, "name", o.Name, "REQUIRED. Sub-application name in kebab-case (e.g., user-center).")
	cmd.Flags().IntVar(&o.Port, "port", o.Port, "Sub-application dev-server port.")
	cmd.Flags().StringVar(&o.Title, "title", o.Title, "Registration title shown in the main app (default: name).")
	cmd.Flags().StringVar(&o.Description, "description", o.Description, "Sub-application description.")
	cmd.Flags().StringVar(&o.Category, "category", o.Category, "Main-app first-level category key (e.g., platform).")
	cmd.Flags().StringVar(&o.SubCategory, "sub-category", o.SubCategory, "Main-app second-level category key (e.g., app).")

	_ = cmd.MarkFlagRequired("name")

	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves the console project directory and builds the render data.
func (o *MicroOptions) Complete(_ cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")

	rootDir, err := resolveRootDir(args)
	if err != nil {
		return err
	}
	o.RootDir = rootDir

	if o.Title == "" {
		o.Title = o.Name
	}

	o.data = &microAppData{
		Name:        o.Name,
		PascalName:  toPascalCase(o.Name),
		TitleCase:   toTitleCase(o.Name),
		Abbreviate:  toAbbreviate(o.Name),
		Port:        o.Port,
		Description: o.Description,
	}
	return nil
}

// Validate checks required inputs and verifies the target is a console project.
func (o *MicroOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.Name == "" {
		return fmt.Errorf("--name is required; it specifies the sub-application name (e.g., user-center)")
	}
	if !namePattern.MatchString(o.Name) {
		return fmt.Errorf("--name %q is invalid: must contain only lowercase letters, digits and hyphens, and start with a letter", o.Name)
	}
	if o.Port < 1024 || o.Port > 65535 {
		return fmt.Errorf("--port must be in range 1024-65535")
	}
	if o.Category == "" || o.SubCategory == "" {
		return fmt.Errorf("--category and --sub-category are required for registration")
	}

	// The target directory must be a console project.
	workspace := filepath.Join(o.RootDir, "pnpm-workspace.yaml")
	mainApp := filepath.Join(o.RootDir, "apps", "main")
	if _, err := os.Stat(workspace); err != nil {
		return fmt.Errorf("%q is not a console project (missing pnpm-workspace.yaml); run 'harness create console' first", o.RootDir)
	}
	if _, err := os.Stat(mainApp); err != nil {
		return fmt.Errorf("%q is not a console project (missing apps/main); run 'harness create console' first", o.RootDir)
	}

	return nil
}

// Run renders the sub-application, registers it, and prints next steps.
func (o *MicroOptions) Run(_ cmdutil.Factory, _ genericiooptions.IOStreams, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)

	appDir := filepath.Join(o.RootDir, "apps", o.Name)
	if err := renderFrontendDir(fm, "/console/micro", appDir, o.data.placeholders()); err != nil {
		return err
	}

	// Automatically register the sub-app in the main app's config.
	reg := file.SubAppRegistration{
		Name:        o.Name,
		URL:         fmt.Sprintf("http://localhost:%d", o.Port),
		Title:       o.Title,
		Icon:        "📦",
		Category:    o.Category,
		SubCategory: o.SubCategory,
		Description: o.Description,
	}
	useSubAppConfig := filepath.Join(o.RootDir, "apps", "main", "src", "hooks", "useSubAppConfig.ts")
	if err := fm.RegisterSubApp(useSubAppConfig, reg); err != nil {
		return err
	}

	if o.ShowTips {
		fmt.Printf("\n%s Sub-application %q creation succeeded %s\n", emoji.CheckMarkButton, o.Name, color.GreenString(filepath.Join(o.RootDir, "apps", o.Name)))
		fmt.Printf("%s Next steps %s:\n\n", emoji.Parse(":computer:"), emoji.Parse(":point_down:"))
		fmt.Println(color.WhiteString("$ pnpm install"), color.CyanString("# install dependencies"))
		fmt.Println(color.WhiteString("$ cd apps/%s && pnpm mock:init", o.Name), color.CyanString("# init MSW service worker"))
		fmt.Println(color.CyanString("# %s is already registered in apps/main/src/hooks/useSubAppConfig.ts", o.Name))
		fmt.Println()
		fmt.Printf("%s Run independently:  %s\n", emoji.Rocket, color.WhiteString("pnpm dev --filter @nexus/%s  →  http://localhost:%d", o.Name, o.Port))
		fmt.Printf("%s Run in micro-frontend mode:  %s\n", emoji.Rocket, color.WhiteString("pnpm dev  →  http://localhost:3000/app/%s", o.Name))
		PrintClosingTips(o.Name)
	}
	return nil
}
