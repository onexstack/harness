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
	"code.feizaonet.com/ai/harness/internal/harness/spec"
	"code.feizaonet.com/ai/harness/internal/harness/spec/openapi"
	"code.feizaonet.com/ai/harness/internal/harness/types"
	"code.feizaonet.com/ai/harness/internal/harness/validation"
)

// APIOptions holds flags and runtime context for the 'create api' command.
type APIOptions struct {
	RootDir string

	Kinds      []string // Resource kinds to generate (snake_case recommended)
	BinaryName string   // Target web server/binary name
	JobServer  string   // Target job server name (optional)
	Force      bool     // Overwrite files if they exist

	OpenAPISpec string // Path to an OpenAPI 3.0/3.1 JSON/YAML spec
	Spec        *spec.Spec

	APIVersion string // API version, e.g., "v1"
	ShowTips   bool   // Print getting-started hints

	Project *types.Project // Loaded project metadata

	genericiooptions.IOStreams
}

var (
	apiLongDesc = templates.LongDesc(`
        Create API resources for your project.

        This command scaffolds API artifacts (proto, handlers, validation, store, biz, model) for the given kinds.
        Optionally, it can also scaffold async job handlers if --job-server is specified.`)

	apiExamples = templates.Examples(`
        # Create API resources for a specific kind
        harness create api --kinds post --binary-name mb-apiserver

        # Create API resources and an async job handler in 'mb-jobserver'
        harness create api --kinds post --binary-name mb-apiserver --job-server mb-jobserver

        # Create multiple kinds
        harness create api --kinds cron_job,job --binary-name mb-apiserver`)
)

// NewAPIOptions creates a default APIOptions.
func NewAPIOptions(io genericiooptions.IOStreams) *APIOptions {
	return &APIOptions{
		APIVersion: "v1",
		ShowTips:   true,
		IOStreams:  io,
	}
}

// NewCmdAPI builds the 'create api' cobra command.
func NewCmdAPI(factory cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewAPIOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "api",
		DisableFlagsInUseLine: true,
		Short:                 "Create API resources",
		Long:                  apiLongDesc,
		Example:               apiExamples,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(factory, cmd, args))
			cmdutil.CheckErr(o.Validate(cmd, args))
			cmdutil.CheckErr(o.Run(factory, args))
		},
	}

	// Flags
	cmd.Flags().StringSliceVarP(&o.Kinds, "kinds", "", o.Kinds, "Resource kinds to generate in snake_case (e.g., cron_job).")
	cmd.Flags().StringVarP(&o.BinaryName, "binary-name", "b", o.BinaryName, "Target binary/web server name (e.g., mb-apiserver).")
	cmd.Flags().StringVarP(&o.JobServer, "job-server", "j", o.JobServer, "Target job server name to add async logic (e.g., mb-jobserver).")
	cmd.Flags().StringVarP(&o.OpenAPISpec, "openapi-spec", "s", o.OpenAPISpec, "Path to an OpenAPI 3.0/3.1 JSON/YAML spec to generate resources from.")

	// Add hidden flags
	cmd.Flags().StringVar(&o.RootDir, "root-dir", "", "Project root directory (defaults to current directory).")
	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves working directory and loads project metadata.
func (o *APIOptions) Complete(factory cmdutil.Factory, cmd *cobra.Command, args []string) error {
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

	// If a single web server exists and BinaryName not set, default to it.
	if o.BinaryName == "" && len(proj.WebServers) == 1 {
		o.BinaryName = proj.WebServers[0].BinaryName
	}

	// If a single job server exists and JobServer not set, do NOT default to it,
	// as the user might only want API without async jobs. But we can validate later.

	o.Project = proj

	// Reject the mutually exclusive combination before touching the spec file:
	// otherwise a missing spec path masks the real mistake ("--kinds and
	// --openapi-spec are mutually exclusive") with "no such file".
	if o.OpenAPISpec != "" && cmd.Flags().Changed("kinds") {
		return fmt.Errorf("--kinds and --openapi-spec are mutually exclusive; specify exactly one source")
	}

	// Parse the OpenAPI spec eagerly so failures surface before any generation.
	if o.OpenAPISpec != "" {
		s, err := openapi.Parse(o.OpenAPISpec)
		if err != nil {
			return err
		}
		o.Spec = s
		for _, res := range s.Resources {
			o.Kinds = append(o.Kinds, res.Lower)
		}
	}

	return nil
}

// Validate checks required inputs and project state.
func (o *APIOptions) Validate(cmd *cobra.Command, args []string) error {
	kindsSet := cmd.Flags().Changed("kinds")
	specSet := cmd.Flags().Changed("openapi-spec")
	if kindsSet && specSet {
		return fmt.Errorf("--kinds and --openapi-spec are mutually exclusive; specify exactly one source")
	}
	if !kindsSet && !specSet {
		return fmt.Errorf("either --kinds or --openapi-spec must be provided")
	}
	if kindsSet && len(o.Kinds) == 0 {
		return fmt.Errorf("--kinds must not be empty")
	}
	if o.Spec != nil && len(o.Spec.Resources) == 0 {
		return fmt.Errorf("openapi spec contains no resources")
	}
	for _, kind := range o.Kinds {
		if err := validation.ValidateKind(kind); err != nil {
			return err
		}
	}
	ws := o.Project.FindWebServer(o.BinaryName)
	if ws == nil {
		return fmt.Errorf("web server/binary %q not found in project; use --binary-name", o.BinaryName)
	}
	return nil
}

// Run generates files for each kind and updates related components.
func (o *APIOptions) Run(f cmdutil.Factory, args []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)

	ws := o.Project.FindWebServer(o.BinaryName).Complete(o.Project)
	if o.Spec != nil {
		for _, res := range o.Spec.Resources {
			ws.PrepareRESTMetadataFromSpec(res)
			if err := o.generateResource(f, fm, ws, res.Lower); err != nil {
				return err
			}
		}
	} else {
		for _, kind := range o.Kinds {
			ws.PrepareRESTMetadata(kind)
			if err := o.generateResource(f, fm, ws, kind); err != nil {
				return err
			}
		}
	}

	if o.ShowTips {
		o.PrintGettingStarted(ws)
	}
	return nil
}

// generateResource materializes files and wires store/biz for one resource.
func (o *APIOptions) generateResource(f cmdutil.Factory, fm *file.FileManager, ws *types.WebServer, kind string) error {
	// Generate files (proto, handlers, validation, store, biz, model).
	if ws.R.Spec != nil {
		if err := o.GenerateSpecFiles(fm, ws); err != nil {
			return err
		}
	} else {
		if err := o.GenerateFiles(fm, ws); err != nil {
			return err
		}
	}

	if o.JobServer != "" {
		jobCmd := NewCmdJob(f, o.IOStreams)
		jobCmd.SetArgs([]string{"--root-dir", o.RootDir, "--binary-name", o.JobServer, "--kinds", kind, "--show-tips=false"})
		if err := jobCmd.Execute(); err != nil {
			return err
		}
	}

	if known.IsRPCWebFramework(ws.WebFramework) {
		// Update proto: append new gRPC service/methods and import
		if err := fm.AddNewGRPCMethod(ws); err != nil {
			return err
		}
		// Append non-CRUD (Expansion) RPC declarations.
		if err := fm.AddCustomRPCMethods(ws); err != nil {
			return err
		}
	}

	// Update store.go
	internalDir := filepath.Join(o.Project.M.WorkDir, fmt.Sprintf("internal/%s", ws.Name))
	if err := fm.AddNewMethod("store", filepath.Join(internalDir, "store", "store.go"), ws, ""); err != nil {
		return err
	}

	importPathSuffix := ws.R.SingularLower
	if ws.R.ResourcePathPrefix != "" {
		importPathSuffix = fmt.Sprintf("%s/%s", ws.R.ResourcePathPrefix, ws.R.SingularLower)
	}
	// Update biz.go
	if err := fm.AddNewMethod(
		"biz",
		filepath.Join(internalDir, "biz", "biz.go"),
		ws,
		fmt.Sprintf("%s/internal/%s/biz/%s/%s",
			o.Project.M.ModuleName,
			ws.Name,
			o.Project.M.APIVersion,
			importPathSuffix,
		),
	); err != nil {
		return err
	}
	return nil
}

// GenerateFiles materializes files for the selected web server and kind.
func (o *APIOptions) GenerateFiles(fm *file.FileManager, ws *types.WebServer) error {
	pairs := map[string]string{
		filepath.Join(ws.APIDir(), ws.R.SingularLower+".proto"):      "/project/pkg/api/apiserver/v1/post.proto",
		filepath.Join(ws.PkgDir(), "validation", ws.R.FileName):      "/project/internal/apiserver/pkg/validation/post.go",
		filepath.Join(ws.StoreDir(), ws.R.FileName):                  "/project/internal/apiserver/store/post.go",
		filepath.Join(ws.RESTBizFile()):                              "/project/internal/apiserver/biz/v1/post/post.go",
		filepath.Join(ws.ModelDir(), ws.R.FileName):                  "/project/internal/apiserver/model/post.gen.go",
		filepath.Join(ws.ModelDir(), "hook_"+ws.R.FileName):          "/project/internal/apiserver/model/hook_post.go",
		filepath.Join(ws.Proj.InternalPkg(), "errno", ws.R.FileName): "/project/internal/pkg/errno/post.go",
	}

	switch ws.WebFramework {
	case known.WebFrameworkGin:
		pairs[filepath.Join(ws.HandlerDir(), ws.R.FileName)] = "/project/internal/apiserver/handler/gin/post.go"
	case known.WebFrameworkGRPC, known.WebFrameworkGRPCGateway, known.WebFrameworkKratos,
		known.WebFrameworkGoZero, known.WebFrameworkKitex, known.WebFrameworkOneXMesh:
		fw := known.FrameworkDir(ws.WebFramework)
		pairs[filepath.Join("examples/client", ws.R.SingularLower, "main.go")] = "/project/examples/client/post/main.go"
		pairs[filepath.Join(ws.HandlerDir(), ws.R.FileName)] = "/project/internal/apiserver/handler/" + fw + "/post.go"
	case known.WebFrameworkHertz, known.WebFrameworkFiber, known.WebFrameworkEcho,
		known.WebFrameworkIris:
		fw := known.FrameworkDir(ws.WebFramework)
		pairs[filepath.Join(ws.HandlerDir(), ws.R.FileName)] = "/project/internal/apiserver/handler/" + fw + "/post.go"
	}

	pairs[filepath.Join(ws.PkgDir(), "conversion", ws.R.FileName)] = "/project/internal/apiserver/pkg/conversion/post.go"

	// Generate templated files using the provided template engine
	if err := helper.RenderTemplate(
		fm,
		pairs,
		helper.GetTemplateFuncMap(),
		&types.TemplateData{Project: o.Project, Web: ws},
	); err != nil {
		return err
	}

	return nil
}

// GenerateSpecFiles materializes files for a resource derived from an OpenAPI
// spec. It reuses the shared store/hook/errno/handler/conversion/validation
// templates and swaps in field/operation-aware model and proto templates.
func (o *APIOptions) GenerateSpecFiles(fm *file.FileManager, ws *types.WebServer) error {
	pairs := map[string]string{
		filepath.Join(ws.APIDir(), ws.R.SingularLower+".proto"):      "/project/pkg/api/apiserver/v1/post_spec.proto",
		filepath.Join(ws.PkgDir(), "validation", ws.R.FileName):      "/project/internal/apiserver/pkg/validation/post_spec.go",
		filepath.Join(ws.StoreDir(), ws.R.FileName):                  "/project/internal/apiserver/store/post_spec.go",
		filepath.Join(ws.RESTBizFile()):                              "/project/internal/apiserver/biz/v1/post/post_spec.go",
		filepath.Join(ws.ModelDir(), ws.R.FileName):                  "/project/internal/apiserver/model/post_spec.gen.go",
		filepath.Join(ws.ModelDir(), "hook_"+ws.R.FileName):          "/project/internal/apiserver/model/hook_post.go",
		filepath.Join(ws.Proj.InternalPkg(), "errno", ws.R.FileName): "/project/internal/pkg/errno/post.go",
	}

	switch ws.WebFramework {
	case known.WebFrameworkGin:
		pairs[filepath.Join(ws.HandlerDir(), ws.R.FileName)] = "/project/internal/apiserver/handler/gin/post_spec.go"
	case known.WebFrameworkGRPC, known.WebFrameworkGRPCGateway:
		fw := known.FrameworkDir(ws.WebFramework)
		pairs[filepath.Join("examples/client", ws.R.SingularLower, "main.go")] = "/project/examples/client/post/main.go"
		pairs[filepath.Join(ws.HandlerDir(), ws.R.FileName)] = "/project/internal/apiserver/handler/" + fw + "/post_spec.go"
	case known.WebFrameworkKratos, known.WebFrameworkGoZero, known.WebFrameworkKitex, known.WebFrameworkOneXMesh:
		fw := known.FrameworkDir(ws.WebFramework)
		pairs[filepath.Join("examples/client", ws.R.SingularLower, "main.go")] = "/project/examples/client/post/main.go"
		pairs[filepath.Join(ws.HandlerDir(), ws.R.FileName)] = "/project/internal/apiserver/handler/" + fw + "/post_spec.go"
	case known.WebFrameworkHertz, known.WebFrameworkFiber, known.WebFrameworkEcho,
		known.WebFrameworkIris:
		fw := known.FrameworkDir(ws.WebFramework)
		pairs[filepath.Join(ws.HandlerDir(), ws.R.FileName)] = "/project/internal/apiserver/handler/" + fw + "/post_spec.go"
	}

	pairs[filepath.Join(ws.PkgDir(), "conversion", ws.R.FileName)] = "/project/internal/apiserver/pkg/conversion/post_spec.go"

	if err := helper.RenderTemplate(
		fm,
		pairs,
		helper.GetTemplateFuncMap(),
		&types.TemplateData{Project: o.Project, Web: ws},
	); err != nil {
		return err
	}

	return nil
}

// PrintGettingStarted prints follow-up commands to rebuild and generate gRPC assets.
func (o *APIOptions) PrintGettingStarted(ws *types.WebServer) {
	fmt.Printf("\n%s REST resource(s) creation succeeded %s\n", emoji.CheckMarkButton, color.GreenString("%s", strings.Join(o.Kinds, ",")))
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
		color.WhiteString("$ make protoc.%s", ws.Name),
		color.CyanString("# generate gRPC code"),
	)
	fmt.Println(
		color.WhiteString("$ make build BINS=%s", ws.BinaryName),
		color.CyanString("# build %s", ws.BinaryName),
	)
	fmt.Println(color.WhiteString("After restarting, you can run `go run examples/client/<kind>/main.go` to test the new resource."))

	PrintClosingTips(o.Project.M.ProjectName)
}
