package create

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/helper"
	"code.feizaonet.com/ai/harness/internal/harness/types"
)

// ControllerOptions holds flags and runtime state for the 'create controller' command.
type ControllerOptions struct {
	RootDir       string
	Group         string // --group (REQUIRED), e.g. "apps"
	Kind          string // --kind (REQUIRED), e.g. "miner"
	Version       string // --version, defaults to the controller-manager's apiVersion
	BinaryName    string // -b/--binary-name, target controller-manager
	ClusterScoped bool   // --cluster-scoped, the watched resource is cluster-scoped
	Force         bool

	clusterScopedSet bool

	ShowTips bool

	Project *types.Project

	genericiooptions.IOStreams
}

var (
	controllerLongDesc = templates.LongDesc(`
		Add a controller to an existing controller-manager project.

		This command scaffolds a controller-runtime Reconciler under
		internal/controller/<group>/<kind> and registers it with the target
		controller-manager so it can be enabled/disabled via --controllers.

		The controller watches the REST resource (CRD) of the same <group>/<kind>,
		which must live in pkg/apis/<group>/<version>. If it is missing it is
		generated automatically, but only when the project has a declserver
		(see create declserver); otherwise create it first with create crd.`)

	controllerExamples = templates.Examples(`
		# Add a controller watching the "apps/miner" CRD to the controller-manager
		harness create controller --group apps --kind miner -b demo-controller-manager`)
)

// NewControllerOptions creates default ControllerOptions.
func NewControllerOptions(io genericiooptions.IOStreams) *ControllerOptions {
	return &ControllerOptions{
		ShowTips:  true,
		IOStreams: io,
	}
}

// NewCmdController builds the 'create controller' cobra command.
func NewCmdController(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewControllerOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "controller",
		DisableFlagsInUseLine: true,
		Short:                 "Add a controller watching a CRD resource to a controller-manager",
		Long:                  controllerLongDesc,
		Example:               controllerExamples,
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
	cmd.Flags().StringVar(&o.Version, "version", o.Version, "API version (default: the controller-manager apiVersion).")
	cmd.Flags().StringVarP(&o.BinaryName, "binary-name", "b", o.BinaryName, "Target controller-manager binary name (e.g., demo-controller-manager).")
	cmd.Flags().BoolVar(&o.ClusterScoped, "cluster-scoped", o.ClusterScoped,
		"The watched resource is cluster-scoped. When the CRD is already registered, its scope wins and a conflict is an error.")

	_ = cmd.MarkFlagRequired("group")
	_ = cmd.MarkFlagRequired("kind")

	cmd.Flags().StringVar(&o.RootDir, "root-dir", "", "Project root directory (defaults to current directory).")
	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete loads project metadata and resolves the target controller-manager.
func (o *ControllerOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, _ []string) error {
	o.Force, _ = cmd.Flags().GetBool("force")
	o.clusterScopedSet = cmd.Flags().Changed("cluster-scoped")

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

	// Default binary name if there is a single controller-manager.
	if o.BinaryName == "" && len(proj.ControllerManagers) == 1 {
		o.BinaryName = proj.ControllerManagers[0].BinaryName
	}

	// Default version: the declserver's resource API version, because a
	// controller watches what the declserver serves. The controller-manager's
	// own APIVersion is its *config* API (e.g. v1beta1) and using it here
	// silently scaffolds a second copy of every CRD type.
	if o.Version == "" {
		if ds := o.Project.FirstDeclServer(); ds != nil {
			o.Version = ds.APIVersion
		}
	}
	if o.Version == "" {
		if cm := o.Project.FindControllerManager(o.BinaryName); cm != nil {
			o.Version = cm.APIVersion
		}
	}
	if o.Version == "" {
		o.Version = "v1beta1"
	}

	return nil
}

// Validate checks required inputs.
func (o *ControllerOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.Group == "" {
		return fmt.Errorf("--group is required (e.g., apps)")
	}
	if o.Kind == "" {
		return fmt.Errorf("--kind is required (e.g., miner)")
	}
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it selects the target controller-manager")
	}
	if o.Project.FindControllerManager(o.BinaryName) == nil {
		return fmt.Errorf("controller-manager %q not found in project; use --binary-name", o.BinaryName)
	}
	return nil
}

// Run generates the controller and wires it into the controller-manager.
// resolveWatchTarget decides the watched resource's scope and whether its
// status type carries []metav1.Condition.
//
// The registered CRD is authoritative: its scope cannot be changed after the
// fact, and the controller must not write a Conditions field the type does not
// have (types scaffolded by an older harness do not).
func (o *ControllerOptions) resolveWatchTarget() (clusterScoped, statusConditions bool, err error) {
	clusterScoped = o.ClusterScoped
	statusConditions = true

	if ds := o.Project.FirstDeclServer(); ds != nil {
		ds.Complete(o.Project)
		if r := ds.FindResourceByKind(o.Group, o.Version, o.Kind); r != nil {
			if o.clusterScopedSet && r.ClusterScoped != o.ClusterScoped {
				return false, false, fmt.Errorf(
					"resource %s/%s/%s is already registered with clusterScoped=%t; its scope is immutable",
					r.Group, r.Version, r.PluralLower, r.ClusterScoped)
			}
			clusterScoped = r.ClusterScoped
		}
	}

	typeFile := filepath.Join("pkg/apis", o.Group, o.Version, types.KindNaming(o.Kind).SingularLower+"_types.go")
	if data, readErr := os.ReadFile(o.Project.Join(typeFile)); readErr == nil {
		statusConditions = strings.Contains(string(data), "Conditions []metav1.Condition")
	}

	return clusterScoped, statusConditions, nil
}

func (o *ControllerOptions) Run(f cmdutil.Factory, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	cm := o.Project.FindControllerManager(o.BinaryName).Complete(o.Project)

	clusterScoped, statusConditions, err := o.resolveWatchTarget()
	if err != nil {
		return err
	}
	cm.PrepareControllerMetadata(o.Group, o.Version, o.Kind, clusterScoped, statusConditions)

	// Auto-generate the watched CRD type if it does not exist yet.
	if err := o.ensureCRD(fm, cm); err != nil {
		return err
	}

	if err := o.GenerateFiles(fm, cm); err != nil {
		return err
	}

	// Register this controller into the controller-manager wiring. Re-running for
	// the same group/kind must replace the existing entry rather than append a
	// second one: a duplicate emits the same import alias twice in controllers.go
	// and makes NewControllerDescriptors panic on the duplicate controller name.
	controllerName := cm.Controller.ControllerName()
	replaced := false
	for i, registered := range cm.Controllers {
		if registered.ControllerName() == controllerName {
			cm.Controllers[i] = cm.Controller
			replaced = true
			break
		}
	}
	if !replaced {
		cm.Controllers = append(cm.Controllers, cm.Controller)
	}
	if err := o.Project.Save(o.Project.Join("PROJECT")); err != nil {
		return err
	}
	if err := o.RerenderWiring(cm); err != nil {
		return err
	}

	if o.ShowTips {
		fmt.Printf("  generated controller %s (%s)\n", cm.Controller.ControllerName(), cm.Controller.PkgDir())
	}
	return nil
}

// ensureCRD checks whether the watched CRD type exists under pkg/apis/<group>/<version>;
// if not, it generates it using the same code path as "harness create crd".
func (o *ControllerOptions) ensureCRD(fm *file.FileManager, cm *types.ControllerManager) error {
	c := cm.Controller
	typeFile := filepath.Join("pkg/apis", c.Group, c.Version, c.SingularLower+"_types.go")
	if _, err := os.Stat(o.Project.Join(typeFile)); err == nil {
		return nil
	}

	ds := o.Project.FindDeclServer("")
	if ds == nil {
		return fmt.Errorf("watched CRD type %q is missing and no declserver found to generate it; run `harness create declserver` first", typeFile)
	}
	ds = ds.Complete(o.Project)
	ds.PrepareCRDMetadata(c.Group, c.Version, o.Kind, c.ClusterScoped)

	co := &CRDOptions{Project: o.Project, Force: o.Force}

	// The group-level seed files are rendered from the full resource list, so
	// register the kind first.
	ds.UpsertResource(ds.CRD)
	if err := co.GenerateFiles(fm, ds); err != nil {
		return err
	}

	if err := o.Project.Save(o.Project.Join("PROJECT")); err != nil {
		return err
	}
	return co.RerenderWiring(ds)
}

// GenerateFiles materializes the controller source files.
func (o *ControllerOptions) GenerateFiles(fm *file.FileManager, cm *types.ControllerManager) error {
	return renderControllerResource(fm, o.Project, cm, cm.Controller)
}

// controllerFilePairs returns the destination->template mapping for a single controller.
func controllerFilePairs(c *types.ControllerGen) map[string]string {
	ctrlTpl := "/project/controller"
	return map[string]string{
		filepath.Join(c.PkgDir(), "controller.go"): ctrlTpl + "/controller.go",
		filepath.Join(c.PkgDir(), "doc.go"):        ctrlTpl + "/doc.go",
	}
}

// renderControllerResource renders a single controller into the project. It is shared
// by "create controller" (one controller) and "create project" (all controllers in the YAML).
func renderControllerResource(fm *file.FileManager, proj *types.Project, cm *types.ControllerManager, c *types.ControllerGen) error {
	cm.Controller = c
	return helper.RenderTemplate(fm, controllerFilePairs(c), helper.GetTemplateFuncMap(), &types.TemplateData{Project: proj, CM: cm})
}

// RerenderWiring regenerates the controller-manager wiring files from the full
// controller list so all generated controllers are registered (scheme + descriptors).
func (o *ControllerOptions) RerenderWiring(cm *types.ControllerManager) error {
	fmForce := file.NewFileManager(o.RootDir, true)
	pairs := map[string]string{
		filepath.Join(cm.CmdDir(), "app", "controllers.go"): "/project/controllermanager/cmd/app/controllers.go",
		filepath.Join(cm.CmdDir(), "app", "scheme.go"):      "/project/controllermanager/cmd/app/scheme.go",
		// The reconciler imports this package; projects scaffolded before it
		// existed must get it when their next controller is added.
		filepath.Join("internal/controller/support/status.go"): "/project/controller/support/status.go",
	}
	return helper.RenderTemplate(fmForce, pairs, helper.GetTemplateFuncMap(), &types.TemplateData{Project: o.Project, CM: cm})
}
