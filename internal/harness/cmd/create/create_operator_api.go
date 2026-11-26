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

// OperatorAPIOptions holds flags and runtime state for the 'create operator-api'
// command.
type OperatorAPIOptions struct {
	RootDir       string
	Group         string // --group (REQUIRED), e.g. "batch"
	Kind          string // --kind (REQUIRED), e.g. "cronjob"
	Version       string // --version, defaults to the operator's apiVersion
	BinaryName    string // -b/--binary-name, target operator
	ClusterScoped bool   // --cluster-scoped, the resource lives outside a namespace
	Force         bool

	ShowTips bool

	Project *types.Project

	genericiooptions.IOStreams
}

var (
	operatorAPILongDesc = templates.LongDesc(`
		Add a CRD and its controller to an existing operator project.

		This command scaffolds the CRD types under pkg/apis/<group>/<version> and a
		controller-runtime Reconciler under internal/controller/<set>/<kind>, then
		registers both with the target operator (patching cmd/<binary>/app/controllers.go).

		The CRD generation reuses "harness create crd" (shared pkg/apis type files) and
		the controller generation reuses "harness create controller" (shared reconciler
		scaffolding), adapted for the operator's controller-runtime wiring.`)

	operatorAPIExamples = templates.Examples(`
		# Add a "batch" group resource "cronjob" to the operator
		harness create operator-api --group batch --kind cronjob -b demo-op`)
)

// NewOperatorAPIOptions creates default OperatorAPIOptions.
func NewOperatorAPIOptions(io genericiooptions.IOStreams) *OperatorAPIOptions {
	return &OperatorAPIOptions{
		ShowTips:  true,
		IOStreams: io,
	}
}

// NewCmdOperatorAPI builds the 'create operator-api' cobra command.
func NewCmdOperatorAPI(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewOperatorAPIOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "operator-api",
		DisableFlagsInUseLine: true,
		Short:                 "Add a CRD and its controller to an operator",
		Long:                  operatorAPILongDesc,
		Example:               operatorAPIExamples,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, cmd, args))
			cmdutil.CheckErr(o.Validate(cmd, args))
			cmdutil.CheckErr(o.Run(f, args))
		},
	}

	cmd.Flags().StringVar(&o.Group, "group", o.Group, "REQUIRED. Short API group name (e.g., batch).")
	cmd.Flags().StringVar(&o.Kind, "kind", o.Kind, "REQUIRED. Resource kind in snake_case (e.g., cronjob).")
	cmd.Flags().StringVar(&o.Version, "version", o.Version, "API version (default: the operator apiVersion).")
	cmd.Flags().StringVarP(&o.BinaryName, "binary-name", "b", o.BinaryName, "Target operator binary name (e.g., demo-op).")
	cmd.Flags().BoolVar(&o.ClusterScoped, "cluster-scoped", o.ClusterScoped,
		"Serve the resource outside a namespace (/apis/<group>/<version>/<plural>), like Node or ClusterRole.")

	_ = cmd.MarkFlagRequired("group")
	_ = cmd.MarkFlagRequired("kind")

	cmd.Flags().StringVar(&o.RootDir, "root-dir", "", "Project root directory (defaults to current directory).")
	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete loads project metadata and resolves the target operator.
func (o *OperatorAPIOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, _ []string) error {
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

	// Default binary name if there is a single operator.
	if o.BinaryName == "" && len(proj.Operators) == 1 {
		o.BinaryName = proj.Operators[0].BinaryName
	}

	// Default version from the target operator.
	if o.Version == "" {
		if op := o.Project.FindOperator(o.BinaryName); op != nil {
			o.Version = op.APIVersion
		}
	}
	if o.Version == "" {
		o.Version = "v1beta1"
	}

	return nil
}

// Validate checks required inputs.
func (o *OperatorAPIOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.Group == "" {
		return fmt.Errorf("--group is required (e.g., batch)")
	}
	if o.Kind == "" {
		return fmt.Errorf("--kind is required (e.g., cronjob)")
	}
	if o.BinaryName == "" {
		return fmt.Errorf("--binary-name is required; it selects the target operator")
	}
	if o.Project.FindOperator(o.BinaryName) == nil {
		return fmt.Errorf("operator %q not found in project; use --binary-name", o.BinaryName)
	}
	return nil
}

// Run generates the CRD + controller and wires them into the operator.
func (o *OperatorAPIOptions) Run(f cmdutil.Factory, _ []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)
	op := o.Project.FindOperator(o.BinaryName).Complete(o.Project)

	statusConditions := operatorTypeHasConditions(o.Project, o.Group, o.Version, o.Kind)
	crd := prepareOperatorCRD(op, o.Group, o.Version, o.Kind, o.ClusterScoped)
	ctrl := prepareOperatorController(op, o.Group, o.Version, o.Kind, o.ClusterScoped, statusConditions)

	// Record both before rendering: pkg/apis/<group>/<version>/register.go lists
	// every kind of its group, so a render that runs before the append writes a
	// scheme registration that is missing the kind being added — the operator
	// then fails at startup with "no kind is registered for the type".
	op.UpsertResource(crd)
	op.UpsertController(ctrl)

	// Generate the CRD types if they do not exist yet.
	if err := o.ensureCRD(fm, op, crd); err != nil {
		return err
	}

	// Generate the reconciler.
	if err := renderOperatorControllerResource(fm, o.Project, op, ctrl); err != nil {
		return err
	}

	// Persist the new CRD + controller and re-render the operator wiring.
	if err := o.Project.Save(o.Project.Join("PROJECT")); err != nil {
		return err
	}
	if err := o.RerenderWiring(op); err != nil {
		return err
	}

	if o.ShowTips {
		fmt.Printf("  generated CRD %s/%s and controller %s\n", crd.GroupName, o.Version, ctrl.ControllerName())
	}
	return nil
}

// ensureCRD checks whether the watched CRD types exist under pkg/apis/<group>/<version>;
// if not, it generates them using the shared CRD base file set (same as create crd).
func (o *OperatorAPIOptions) ensureCRD(fm *file.FileManager, op *types.Operator, crd *types.CRDGen) error {
	typeFile := filepath.Join("pkg/apis", crd.Group, crd.Version, crd.SingularLower+"_types.go")
	if _, err := os.Stat(o.Project.Join(typeFile)); err == nil {
		return nil
	}
	return renderOperatorCRDResource(fm, o.Project, op, crd)
}

// RerenderWiring regenerates the operator wiring file (app/controllers.go) from the
// full controller list so all generated CRDs and reconcilers are registered, and
// re-renders each group's scheme registration so it names every kind of the group.
func (o *OperatorAPIOptions) RerenderWiring(op *types.Operator) error {
	fmForce := file.NewFileManager(o.RootDir, true)
	pairs := map[string]string{
		filepath.Join(op.CmdDir(), "app", "controllers.go"):    "/project/operator/cmd/app/controllers.go",
		filepath.Join("internal/controller/support/status.go"): "/project/controller/support/status.go",
	}
	if err := helper.RenderTemplate(fmForce, pairs, helper.GetTemplateFuncMap(), &types.TemplateData{Project: o.Project, Op: op}); err != nil {
		return err
	}

	// register.go is rendered per group: the template reads the group off the
	// CRD and the kind list off the operator's full resource list.
	rendered := map[string]bool{}
	for _, c := range op.Resources {
		key := c.Group + "/" + c.Version
		if rendered[key] {
			continue
		}
		rendered[key] = true

		groupPairs := map[string]string{
			filepath.Join("pkg/apis", c.Group, c.Version, "register.go"): "/project/declserver-crd/register.go",
			filepath.Join("pkg/apis", c.Group, "register.go"):            "/project/declserver-crd/internal_register.go",
			// Deepcopy/conversion seeds cover every kind of the group; re-render
			// them so the operator builds right after adding a kind.
			filepath.Join("pkg/apis", c.Group, c.Version, "zz_generated.deepcopy.go"):   "/project/declserver-crd/deepcopy.go",
			filepath.Join("pkg/apis", c.Group, c.Version, "zz_generated.conversion.go"): "/project/declserver-crd/conversion.go",
			filepath.Join("pkg/apis", c.Group, "zz_generated.deepcopy.go"):               "/project/declserver-crd/internal_deepcopy.go",
		}
		if err := helper.RenderTemplate(fmForce, groupPairs, helper.GetTemplateFuncMap(), &types.TemplateData{
			Project: o.Project,
			Decl:    &types.DeclServer{CRD: c, Resources: op.Resources, SchemeResources: o.Project.AllCRDResources()},
		}); err != nil {
			return err
		}
	}

	return nil
}

// prepareOperatorCRD builds the CRD metadata for the operator (shared naming logic).
func prepareOperatorCRD(op *types.Operator, group, version, kind string, clusterScoped bool) *types.CRDGen {
	return op.BuildCRD(group, version, kind, clusterScoped)
}

// prepareOperatorController builds the controller metadata for the operator.
// The controller watches pkg/apis/<group>/<version> but lives under
// internal/controller/<set>/<kind>.
func prepareOperatorController(op *types.Operator, group, version, kind string, clusterScoped, statusConditions bool) *types.ControllerGen {
	return op.BuildController(group, version, kind, clusterScoped, statusConditions)
}

// operatorTypeHasConditions reports whether the existing type file exposes
// status.conditions. Types scaffolded before that field existed must not be
// written to by the generated reconciler.
func operatorTypeHasConditions(proj *types.Project, group, version, kind string) bool {
	typeFile := filepath.Join("pkg/apis", group, version, types.KindNaming(kind).SingularLower+"_types.go")
	data, err := os.ReadFile(proj.Join(typeFile))
	if err != nil {
		// The type will be generated from the current template, which has it.
		return true
	}
	return strings.Contains(string(data), "Conditions []metav1.Condition")
}

// operatorControllerFilePairs returns the destination->template mapping for a single
// operator reconciler. It reuses the controller-manager reconciler template but
// places the code under internal/controller/<set>/<kind>.
func operatorControllerFilePairs(op *types.Operator, c *types.ControllerGen) map[string]string {
	ctrlTpl := "/project/controller"
	dir := filepath.Join(op.ControllerPkgPrefix(), c.SingularLower)
	return map[string]string{
		filepath.Join(dir, "controller.go"): ctrlTpl + "/controller.go",
		filepath.Join(dir, "doc.go"):        ctrlTpl + "/doc.go",
	}
}

// renderOperatorCRDResource renders a single CRD type set (pkg/apis/<group>) for an
// operator. It reuses the declserver CRD base templates (shared pkg/apis type files),
// so it must see the operator's full resource list: register.go names every kind of
// the group, not just the one being added.
func renderOperatorCRDResource(fm *file.FileManager, proj *types.Project, op *types.Operator, c *types.CRDGen) error {
	return helper.RenderTemplate(fm, crdBaseFilePairs(c), helper.GetTemplateFuncMap(),
		&types.TemplateData{Project: proj, Decl: &types.DeclServer{CRD: c, Resources: op.Resources}})
}

// renderOperatorControllerResource renders a single reconciler for an operator. It
// reuses the controller-manager reconciler template via a scratch ControllerManager
// that carries the per-controller metadata.
func renderOperatorControllerResource(fm *file.FileManager, proj *types.Project, op *types.Operator, c *types.ControllerGen) error {
	return helper.RenderTemplate(fm, operatorControllerFilePairs(op, c), helper.GetTemplateFuncMap(),
		&types.TemplateData{Project: proj, CM: &types.ControllerManager{Controller: c}})
}
