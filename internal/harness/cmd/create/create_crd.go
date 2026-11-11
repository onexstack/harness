package create

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/helper"
	"code.feizaonet.com/ai/harness/internal/harness/types"
)

// CRDOptions holds flags and runtime state for the 'create crd' command.
type CRDOptions struct {
	RootDir    string
	Group      string // --group (REQUIRED), e.g. "apps"
	Kind       string // --kind (REQUIRED), e.g. "miner"
	Version    string // --version, defaults to the declserver's apiVersion
	BinaryName string // -b/--binary-name, target declserver
	Force      bool

	ShowTips bool

	Project *types.Project

	genericiooptions.IOStreams
}

var (
	crdLongDesc = templates.LongDesc(`
		Add a REST resource (CRD) to an existing declarative (declserver) project.

		This command scaffolds the types, scheme registration, install package,
		REST storage and strategy for a single resource kind, and auto-registers it
		into the target declserver (patching cmd/<binary>/apiserver.go and
		import_known_versions.go).`)

	crdExamples = templates.Examples(`
		# Add an "apps" group resource "miner" to the declserver
		harness create crd --group apps --kind miner -b demo-apiserver`)
)

// NewCRDOptions creates default CRDOptions.
func NewCRDOptions(io genericiooptions.IOStreams) *CRDOptions {
	return &CRDOptions{
		ShowTips:  true,
		IOStreams: io,
	}
}

// NewCmdCRD builds the 'create crd' cobra command.
func NewCmdCRD(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewCRDOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "crd",
		DisableFlagsInUseLine: true,
		Short:                 "Add a REST resource (CRD) to a declserver",
		Long:                  crdLongDesc,
		Example:               crdExamples,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, cmd, args))
			cmdutil.CheckErr(o.Validate(cmd, args))
			cmdutil.CheckErr(o.Run(f, args))
		},
	}

	cmd.Flags().StringVar(&o.Group, "group", o.Group, "REQUIRED. Short API group name (e.g., apps).")
	cmd.Flags().StringVar(&o.Kind, "kind", o.Kind, "REQUIRED. Resource kind in snake_case (e.g., miner).")
	cmd.Flags().StringVar(&o.Version, "version", o.Version, "API version (default: the declserver apiVersion).")
	cmd.Flags().StringVarP(&o.BinaryName, "binary-name", "b", o.BinaryName, "Target declserver binary name (e.g., demo-apiserver).")

	_ = cmd.MarkFlagRequired("group")
	_ = cmd.MarkFlagRequired("kind")

	cmd.Flags().StringVar(&o.RootDir, "root-dir", "", "Project root directory (defaults to current directory).")
	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete loads project metadata and resolves the target declserver.
func (o *CRDOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, _ []string) error {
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
	o.Project = proj

	// Default binary name if there is a single declserver.
	if o.BinaryName == "" && len(proj.DeclServers) == 1 {
		o.BinaryName = proj.DeclServers[0].BinaryName
	}

	// Default version from the target declserver.
	if o.Version == "" {
		if ds := o.Project.FindDeclServer(o.BinaryName); ds != nil {
			o.Version = ds.APIVersion
		}
	}

	return nil
}

// Validate checks required inputs.
func (o *CRDOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.Group == "" {
		return fmt.Errorf("--group is required (e.g., apps)")
	}
	if o.Kind == "" {
		return fmt.Errorf("--kind is required (e.g., miner)")
	}
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it selects the target declserver")
	}
	if o.Project.FindDeclServer(o.BinaryName) == nil {
		return fmt.Errorf("declserver %q not found in project; use --binary-name", o.BinaryName)
	}
	return nil
}

// Run generates the resource and wires it into the declserver.
func (o *CRDOptions) Run(f cmdutil.Factory, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	ds := o.Project.FindDeclServer(o.BinaryName).Complete(o.Project)
	ds.PrepareCRDMetadata(o.Group, o.Version, o.Kind)

	if err := o.GenerateFiles(fm, ds); err != nil {
		return err
	}

	// Register this resource into the declserver wiring and re-render the
	// cmd/<binary> assembly files so the group is auto-registered.
	ds.Resources = append(ds.Resources, ds.CRD)
	if err := o.Project.Save(o.Project.Join("PROJECT")); err != nil {
		return err
	}
	if err := o.RerenderWiring(ds); err != nil {
		return err
	}

	if o.ShowTips {
		fmt.Printf("  generated CRD %s.%s/%s\n", o.Group, o.Project.M.ModuleName, o.Version)
		// The zz_generated.*.go seeds are only written for a kind that has no
		// generated file yet, and they cover that one kind only: the project
		// keeps compiling after the first 'create crd' but not after the
		// second one in the same group until the generators run again.
		fmt.Printf("  next: make gen-k8s && make build\n")
	}
	return nil
}

// GenerateFiles materializes the resource files.
func (o *CRDOptions) GenerateFiles(fm *file.FileManager, ds *types.DeclServer) error {
	return renderCRDResource(fm, o.Project, ds, ds.CRD)
}

// crdFilePairs returns the destination->template mapping for a single CRD resource.
// It is the union of the common pkg/apis type files (crdBaseFilePairs) and the
// declserver-specific REST storage layer (crdDeclServerFilePairs).
func crdFilePairs(c *types.CRDGen) map[string]string {
	pairs := crdBaseFilePairs(c)
	for dst, tpl := range crdDeclServerFilePairs(c) {
		pairs[dst] = tpl
	}
	return pairs
}

// crdBaseFilePairs returns the destination->template mapping for the CRD type
// files shared by both the declarative (declserver) apiserver and the
// controller-runtime operator: pkg/apis/<group>[/<version>] typed API surface.
func crdBaseFilePairs(c *types.CRDGen) map[string]string {
	crdTpl := "/project/declserver-crd"

	return map[string]string{
		filepath.Join("pkg/apis", c.Group, c.Version, "doc.go"):                     crdTpl + "/doc.go",
		filepath.Join("pkg/apis", c.Group, c.Version, c.SingularLower+"_types.go"):  crdTpl + "/types.go",
		filepath.Join("pkg/apis", c.Group, c.Version, "register.go"):                crdTpl + "/register.go",
		filepath.Join("pkg/apis", c.Group, c.Version, "zz_generated.deepcopy.go"):   crdTpl + "/deepcopy.go",
		filepath.Join("pkg/apis", c.Group, c.Version, "zz_generated.conversion.go"): crdTpl + "/conversion.go",
		filepath.Join("pkg/apis", c.Group, c.Version, "zz_generated.defaults.go"):   crdTpl + "/defaults.go",
		filepath.Join("pkg/apis", c.Group, c.SingularLower+"_types.go"):             crdTpl + "/internal_types.go",
		filepath.Join("pkg/apis", c.Group, "doc.go"):                                crdTpl + "/internal_doc.go",
		filepath.Join("pkg/apis", c.Group, "register.go"):                           crdTpl + "/internal_register.go",
		filepath.Join("pkg/apis", c.Group, "zz_generated.deepcopy.go"):              crdTpl + "/internal_deepcopy.go",
	}
}

// crdDeclServerFilePairs returns the destination->template mapping for the
// declserver-specific REST storage layer (install + registry strategy/storage).
func crdDeclServerFilePairs(c *types.CRDGen) map[string]string {
	crdTpl := "/project/declserver-crd"

	return map[string]string{
		filepath.Join("pkg/apis", c.Group, "install", "install.go"):                                     crdTpl + "/install.go",
		filepath.Join("internal/apiserver/registry", c.Group, c.SingularLower, "strategy.go"):           crdTpl + "/strategy.go",
		filepath.Join("internal/apiserver/registry", c.Group, c.SingularLower, "storage", "storage.go"): crdTpl + "/storage.go",
		filepath.Join("internal/apiserver/registry", c.Group, "rest", "storage_"+c.Group+".go"):         crdTpl + "/provider.go",
	}
}

// renderCRDResource renders a single CRD resource into the project. It is shared by
// "create crd" (one resource) and "create project" (all resources in the YAML).
func renderCRDResource(fm *file.FileManager, proj *types.Project, ds *types.DeclServer, c *types.CRDGen) error {
	ds.CRD = c
	return helper.RenderTemplate(fm, crdFilePairs(c), helper.GetTemplateFuncMap(), &types.TemplateData{Project: proj, Decl: ds})
}

// RerenderWiring regenerates the declserver wiring files from the full resource
// list so that all generated API groups are auto-registered.
func (o *CRDOptions) RerenderWiring(ds *types.DeclServer) error {
	fmForce := file.NewFileManager(o.RootDir, true)
	pairs := map[string]string{
		filepath.Join("cmd", ds.BinaryName, "apiserver.go"):             "/project/declserver/cmd/apiserver.go",
		filepath.Join("cmd", ds.BinaryName, "import_known_versions.go"): "/project/declserver/cmd/import_known_versions.go",
		"scripts/update-codegen.sh":                                     "/project/declserver/scripts/update-codegen.sh",
		// register.go lists every kind of the group, so it must be re-rendered
		// after each new CRD: a skipped file would leave the scheme short of
		// every resource except the first one in that group.
		filepath.Join("pkg/apis", ds.CRD.Group, ds.CRD.Version, "register.go"): "/project/declserver-crd/register.go",
		filepath.Join("pkg/apis", ds.CRD.Group, "register.go"):                 "/project/declserver-crd/internal_register.go",
		// The REST storage provider serves every resource of the group, so it
		// has the same "must be re-rendered" rule as register.go.
		filepath.Join("internal/apiserver/registry", ds.CRD.Group, "rest", "storage_"+ds.CRD.Group+".go"): "/project/declserver-crd/provider.go",
	}
	return helper.RenderTemplate(fmForce, pairs, helper.GetTemplateFuncMap(), &types.TemplateData{Project: o.Project, Decl: ds})
}
