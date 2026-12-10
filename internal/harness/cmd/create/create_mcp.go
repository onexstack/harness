package create

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/enescakir/emoji"
	"github.com/fatih/color"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/helper"
	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/types"
	"code.feizaonet.com/ai/harness/internal/harness/validation"
)

// MCPOptions holds flags and runtime context for the 'create mcp' command.
type MCPOptions struct {
	RootDir string

	Kinds      []string // Tool namespace names to generate (snake_case recommended)
	BinaryName string   // Target MCP server/binary name
	Force      bool     // Overwrite files if they exist

	APIVersion string
	ShowTips   bool // Print getting-started hints

	Project *types.Project // Loaded project metadata

	genericiooptions.IOStreams
}

var (
	mcpLongDesc = templates.LongDesc(`
		Create MCP tool namespaces for your project.

		This command scaffolds MCP tool artifacts (tool implementation and
		registry registration) for the given namespace kinds.`)

	mcpExamples = templates.Examples(`
		# Create an MCP tool namespace
		harness create mcp --kinds mytool --binary-name mb-mcpserver

		# Create multiple tool namespaces
		harness create mcp --kinds search,notify --binary-name mb-mcpserver`)
)

// NewMCPOptions creates a default MCPOptions.
func NewMCPOptions(io genericiooptions.IOStreams) *MCPOptions {
	return &MCPOptions{
		APIVersion: "v1",
		ShowTips:   true,
		IOStreams:  io,
	}
}

// NewCmdMCP builds the 'create mcp' cobra command.
func NewCmdMCP(factory cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewMCPOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "mcp",
		DisableFlagsInUseLine: true,
		Short:                 "Create a new MCP tool namespace",
		Long:                  mcpLongDesc,
		Example:               mcpExamples,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(factory, cmd, args))
			cmdutil.CheckErr(o.Validate(cmd, args))
			cmdutil.CheckErr(o.Run(args))
		},
	}

	// Flags
	cmd.Flags().StringSliceVarP(&o.Kinds, "kinds", "", o.Kinds, "Tool namespace kinds to generate in snake_case (e.g., mytool).")
	cmd.Flags().StringVarP(&o.BinaryName, "binary-name", "b", o.BinaryName, "Target MCP server/binary name (e.g., mb-mcpserver).")

	_ = cmd.MarkFlagRequired("kinds")

	// Hidden flags
	cmd.Flags().StringVar(&o.RootDir, "root-dir", "", "Project root directory (defaults to current directory).")
	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves working directory and loads project metadata.
func (o *MCPOptions) Complete(factory cmdutil.Factory, cmd *cobra.Command, args []string) error {
	// Read persistent flags from the parent 'create' command.
	o.Force, _ = cmd.Flags().GetBool("force")

	if o.RootDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		o.RootDir = wd
	}

	proj, err := loadCompletedProject(o.RootDir)
	if err != nil {
		return err
	}

	// If a single MCP server exists and BinaryName not set, default to it.
	if o.BinaryName == "" && len(proj.MCPServers) == 1 {
		o.BinaryName = proj.MCPServers[0].BinaryName
	}

	o.Project = proj
	return nil
}

// Validate checks required inputs and project state.
func (o *MCPOptions) Validate(cmd *cobra.Command, args []string) error {
	if len(o.Kinds) == 0 {
		return fmt.Errorf("at least one namespace kind must be provided via --kinds")
	}
	for _, kind := range o.Kinds {
		if err := validation.ValidateKind(kind); err != nil {
			return err
		}
	}
	mcp := o.Project.FindMCPServer(o.BinaryName)
	if mcp == nil {
		return fmt.Errorf("MCP server/binary %q not found in project; use --binary-name", o.BinaryName)
	}
	return nil
}

// Run generates files for each tool namespace and updates the tool aggregator.
func (o *MCPOptions) Run(args []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)

	mcp := o.Project.FindMCPServer(o.BinaryName).Complete(o.Project)
	for _, kind := range o.Kinds {
		// Initialize naming metadata (reuses REST logic for Singular/Plural).
		mcp.PrepareRESTMetadata(kind)

		// Generate tool and register files for this namespace.
		if err := o.GenerateFiles(fm, mcp); err != nil {
			return err
		}

		// Update tool/all/all.go to import the new namespace package.
		internalDir := filepath.Join(o.Project.M.WorkDir, fmt.Sprintf("internal/%s", mcp.Name))
		allFile := filepath.Join(internalDir, "tool", "all", "all.go")
		importPath := fmt.Sprintf(`%s/internal/%s/tool/%s`, mcp.Proj.M.ModuleName, mcp.Name, mcp.R.SingularLower)
		if err := fm.AddImportToFile(allFile, "_", importPath); err != nil {
			return err
		}
	}

	if o.ShowTips {
		o.PrintGettingStarted(mcp)
	}
	return nil
}

// GenerateFiles materializes tool namespace files for the selected MCP server and kind.
func (o *MCPOptions) GenerateFiles(fm *file.FileManager, mcp *types.MCPServer) error {
	toolDir := filepath.Join(mcp.ToolDir(), mcp.R.SingularLower)

	pairs := map[string]string{
		filepath.Join(toolDir, mcp.R.SingularLower+".go"): "/project/internal/mcpserver/tool/generic/tool.go",
		filepath.Join(toolDir, "register.go"):             "/project/internal/mcpserver/tool/generic/register.go",
	}

	if err := helper.RenderTemplate(
		fm,
		pairs,
		helper.GetTemplateFuncMap(),
		&types.TemplateData{Project: o.Project, MCP: mcp},
	); err != nil {
		return err
	}

	return nil
}

// PrintGettingStarted prints follow-up commands to rebuild and run.
func (o *MCPOptions) PrintGettingStarted(mcp *types.MCPServer) {
	fmt.Printf("\n%s MCP tool namespace(s) creation succeeded %s\n", emoji.CheckMarkButton, color.GreenString("%s", strings.Join(o.Kinds, ",")))
	if o.Project.Metadata.MakefileMode == known.MakefileModeNone {
		PrintClosingTips(o.Project.M.ProjectName)
		return
	}

	fmt.Printf("%s Use the following command to re-compile the project %s:\n\n", emoji.Parse(":computer:"), emoji.Parse(":point_down:"))

	fmt.Println(
		color.WhiteString("$ cd %s", o.RootDir),
		color.CyanString("# enter project directory"),
	)
	fmt.Println(
		color.WhiteString("$ make build BINS=%s", mcp.BinaryName),
		color.CyanString("# build %s", mcp.BinaryName),
	)
	fmt.Println(color.WhiteString("After restarting, test the new tool via the MCP client."))

	PrintClosingTips(o.Project.M.ProjectName)
}
