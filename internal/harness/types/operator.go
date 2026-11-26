package types

import (
	"path/filepath"
	"strings"

	"github.com/duke-git/lancet/v2/strutil"
)

// Operator describes a controller-runtime style standalone operator component.
// It mirrors onexstack/onex/cmd/onex-job-controller: a single binary that owns a
// set of CRDs (pkg/apis/<group>/<version>) and their reconcilers
// (internal/controller/<set>/<kind>), plus a component config
// (internal/controller/<set>/apis/config).
type Operator struct {
	// BinaryName is the CLI binary name (e.g., "onex-job-controller").
	BinaryName string `yaml:"binaryName"`
	// Domain is the API group suffix (e.g., "onex.io" → group "batch.onex.io").
	Domain string `yaml:"domain,omitempty"`
	// APIVersion is the default version for generated CRD groups (default "v1beta1").
	APIVersion string `yaml:"apiVersion,omitempty"`
	// Group is the CRD API group short name (e.g., "batch"), used for
	// pkg/apis/<group> and the watched type import paths.
	Group string `yaml:"group,omitempty"`
	// Set is the controller set directory name under internal/controller (e.g.,
	// "job"), which also names the component config group. Defaults to Group.
	Set string `yaml:"set,omitempty"`
	// Sample indicates whether the operator also generates the onex-job-controller
	// example (cronjob + job CRDs and controllers). When true, the sample kinds
	// are rendered with dedicated sample templates.
	Sample bool `yaml:"sample,omitempty"`

	// Controller holds the per-controller metadata during "create operator-api"
	// rendering (not serialized).
	Controller *ControllerGen `yaml:"-"`

	// Resources lists the CRDs generated into this operator. Persisted so
	// subsequent "create operator-api" runs can re-render the wiring.
	Resources []*CRDGen `yaml:"resources,omitempty"`
	// Controllers lists the reconcilers generated into this operator. One entry
	// per resource; each watches the CRD of the same group/version/kind.
	Controllers []*ControllerGen `yaml:"controllers,omitempty"`
}

// Complete populates derived fields and sensible defaults.
func (o *Operator) Complete(proj *Project) *Operator {
	if o.Domain == "" {
		o.Domain = "onex.io"
	}
	if o.APIVersion == "" {
		o.APIVersion = "v1beta1"
	}
	if o.Group == "" {
		o.Group = "apps"
	}
	if o.Set == "" {
		o.Set = o.Group
	}

	// The sample operator (onex-job-controller) always owns the cronjob and job
	// kinds; ensure they are present even when the YAML only sets sample: true.
	if o.Sample {
		o.ensureSampleKind("cronjob")
		o.ensureSampleKind("job")
	}

	// Normalize resources declared by "kind" into full CRD metadata.
	for i, r := range o.Resources {
		if r == nil || r.Kind == "" {
			continue
		}
		if r.Version == "" {
			r.Version = o.APIVersion
		}
		if r.Group == "" {
			r.Group = o.Group
		}
		rebuilt := prepareCRDMetadata(o.GroupName(r.Group), r.Group, r.Version, r.Kind, r.ClusterScoped)
		rebuilt.Deprecated = r.Deprecated
		rebuilt.DeprecationWarning = r.DeprecationWarning
		o.Resources[i] = rebuilt
	}

	// Normalize controllers declared by "kind" into full controller metadata.
	for i, cg := range o.Controllers {
		if cg == nil || cg.Kind == "" {
			continue
		}
		if cg.Version == "" {
			cg.Version = o.APIVersion
		}
		if cg.Group == "" {
			cg.Group = o.Group
		}
		cg.GroupName = o.GroupName(cg.Group)
		o.Controllers[i] = prepareControllerMetadata(cg.GroupName, cg.Group, cg.Version, cg.Kind, cg.ClusterScoped, cg.StatusConditions)
	}

	return o
}

// ensureSampleKind appends the given sample kind to Resources and Controllers
// if it is not already present.
func (o *Operator) ensureSampleKind(kind string) {
	hasResource := false
	for _, r := range o.Resources {
		if r != nil && r.Kind == kind {
			hasResource = true
			break
		}
	}
	if !hasResource {
		o.Resources = append(o.Resources, &CRDGen{Group: o.Group, Version: o.APIVersion, Kind: kind})
	}

	hasController := false
	for _, c := range o.Controllers {
		if c != nil && c.Kind == kind {
			hasController = true
			break
		}
	}
	if !hasController {
		o.Controllers = append(o.Controllers, &ControllerGen{Group: o.Group, Version: o.APIVersion, Kind: kind})
	}
}

// CmdDir returns the command directory for the binary: cmd/<binary>.
func (o *Operator) CmdDir() string {
	return filepath.Join("cmd", o.BinaryName)
}

// GroupName returns the fully-qualified API group name for the given short group,
// e.g. GroupName("batch") -> "batch.onex.io".
func (o *Operator) GroupName(group string) string {
	return group + "." + o.Domain
}

// ControllerSet returns the controller set directory name, e.g. "job".
func (o *Operator) ControllerSet() string {
	return o.Set
}

// ConfigName returns the component config type name, e.g. Set "job" -> "JobControllerConfiguration".
func (o *Operator) ConfigName() string {
	return strutil.UpperFirst(strutil.CamelCase(o.Set)) + "ControllerConfiguration"
}

// ConfigGroupName returns the component-config API group name, e.g. "jobcontroller.config.onex.io".
func (o *Operator) ConfigGroupName() string {
	return strings.ToLower(o.Set + "controller.config." + o.Domain)
}

// ConfigPkgDir returns the component config package directory:
// internal/controller/<set>/apis/config.
func (o *Operator) ConfigPkgDir() string {
	return filepath.Join("internal/controller", o.Set, "apis/config")
}

// ControllerPkgPrefix returns the directory where reconcilers live:
// internal/controller/<set>.
func (o *Operator) ControllerPkgPrefix() string {
	return filepath.Join("internal/controller", o.Set)
}

// FindResourceByKind returns the operator's registered resource for the given
// kind, or nil.
func (o *Operator) FindResourceByKind(group, version, kind string) *CRDGen {
	probe := prepareCRDMetadata(o.GroupName(group), group, version, kind, false)
	for _, r := range o.Resources {
		if r == nil {
			continue
		}
		if r.Group == group && r.Version == version && r.PluralLower == probe.PluralLower {
			return r
		}
	}
	return nil
}

// UpsertResource replaces the registered resource with the same
// group/version/plural, or appends it.
func (o *Operator) UpsertResource(r *CRDGen) {
	for i, existing := range o.Resources {
		if existing == nil {
			continue
		}
		if existing.Group == r.Group && existing.Version == r.Version && existing.PluralLower == r.PluralLower {
			o.Resources[i] = r
			return
		}
	}
	o.Resources = append(o.Resources, r)
}

// UpsertController replaces the registered controller for the same kind, or
// appends it.
func (o *Operator) UpsertController(c *ControllerGen) {
	for i, existing := range o.Controllers {
		if existing == nil {
			continue
		}
		if existing.ControllerName() == c.ControllerName() {
			o.Controllers[i] = c
			return
		}
	}
	o.Controllers = append(o.Controllers, c)
}

// BuildCRD builds full CRD metadata for a single kind under the given group and
// version. It mirrors DeclServer's PrepareCRDMetadata naming so the generated
// pkg/apis types are identical to those of "harness create crd".
func (o *Operator) BuildCRD(group, version, kind string, clusterScoped bool) *CRDGen {
	if group == "" {
		group = o.Group
	}
	return prepareCRDMetadata(o.GroupName(group), group, version, kind, clusterScoped)
}

// BuildController builds full controller metadata for a single kind under the
// given group and version. It mirrors ControllerManager's PrepareControllerMetadata
// naming so the watched type identifiers match those of "harness create crd".
func (o *Operator) BuildController(group, version, kind string, clusterScoped, statusConditions bool) *ControllerGen {
	if group == "" {
		group = o.Group
	}
	return prepareControllerMetadata(o.GroupName(group), group, version, kind, clusterScoped, statusConditions)
}

// WatchedVersions returns the distinct (group, version) pairs across all
// controllers, in stable order, for scheme registration.
func (o *Operator) WatchedVersions() []*WatchedVersion {
	seen := map[string]bool{}
	var out []*WatchedVersion
	for _, cg := range o.Controllers {
		if cg == nil {
			continue
		}
		key := cg.Group + "/" + cg.Version
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, &WatchedVersion{
			Group:    cg.Group,
			Version:  cg.Version,
			PkgAlias: cg.PkgAlias(),
		})
	}
	return out
}

// GetClients returns the client kinds configured for this component.
// Operator has no typed-client concept; retained for interface symmetry.
func (o *Operator) GetClients() []string {
	return nil
}

// Pairs returns a map of destination relative paths to template paths for the
// static operator scaffolding (cmd wiring, component config, shared util and
// generic config packages). Per-kind code (pkg/apis CRD types and
// internal/controller/<set>/<kind> reconcilers) is added by "create operator-api"
// or the "--with-sample" sample generator.
//
// The operator reuses the declserver module (identical superset go.mod)
// and the controller-manager's shared pkg/config + internal/pkg/util trees.
func (o *Operator) Pairs() map[string]string {
	pairs := map[string]string{}
	add := func(dst, tpl string) {
		pairs[dst] = tpl
	}

	tpl := "/project/operator"

	// Module (shared with declserver/controller-manager).
	add("go.mod", "/project/declserver/go.mod")
	add("go.sum", "/project/declserver/go.sum")

	// cmd wiring.
	add(filepath.Join(o.CmdDir(), "controller.go"), tpl+"/cmd/main.go")
	add(filepath.Join(o.CmdDir(), "app", "controller.go"), tpl+"/cmd/app/controller.go")
	add(filepath.Join(o.CmdDir(), "app", "controllers.go"), tpl+"/cmd/app/controllers.go")
	add(filepath.Join(o.CmdDir(), "app", "config", "config.go"), tpl+"/cmd/app/config/config.go")
	add(filepath.Join(o.CmdDir(), "app", "options", "options.go"), tpl+"/cmd/app/options/options.go")
	add(filepath.Join(o.CmdDir(), "app", "options", "configfile.go"), tpl+"/cmd/app/options/configfile.go")

	// Component config (internal/controller/<set>/apis/config).
	for dst, src := range operatorConfigFiles(o.ConfigPkgDir(), tpl) {
		add(dst, src)
	}

	// Shared generic config (pkg/config) + internal/pkg/util, reused from the
	// controller-manager templates.
	for _, rel := range operatorGenericConfigFiles {
		add(rel, "/project/controllermanager/"+rel)
	}
	for _, rel := range operatorUtilFiles {
		add(rel, "/project/controllermanager/"+rel)
	}

	// Shared controller helpers. The reconciler template imports this package.
	add(filepath.Join("internal/controller/support/status.go"), "/project/controller/support/status.go")

	// pkg/apis placeholder (CRD types added per-kind).
	add("pkg/apis/doc.go", "/project/declserver/pkg/apis/doc.go")

	return pairs
}

// operatorConfigFiles returns the destination->template mapping for the operator's
// component config package, rooted at internal/controller/<set>/apis/config.
func operatorConfigFiles(pkgDir, tpl string) map[string]string {
	base := tpl + "/internal/controller/apis/config"
	files := []string{
		"doc.go",
		"register.go",
		"types.go",
		"zz_generated.deepcopy.go",
		"latest/latest.go",
		"scheme/scheme.go",
		"validation/validation.go",
		"v1beta1/doc.go",
		"v1beta1/register.go",
		"v1beta1/types.go",
		"v1beta1/defaults.go",
		"v1beta1/zz_generated.conversion.go",
		"v1beta1/zz_generated.deepcopy.go",
		"v1beta1/zz_generated.defaults.go",
	}
	pairs := make(map[string]string, len(files))
	for _, f := range files {
		pairs[filepath.Join(pkgDir, f)] = base + "/" + f
	}
	return pairs
}

// operatorGenericConfigFiles lists the controller-manager template files shared
// as-is (pkg/config generic configuration).
var operatorGenericConfigFiles = []string{
	"pkg/config/doc.go",
	"pkg/config/options/doc.go",
	"pkg/config/options/generic.go",
	"pkg/config/options/mysql.go",
	"pkg/config/options/garbagecollectorcontroller.go",
	"pkg/config/types.go",
	"pkg/config/v1beta1/conversion.go",
	"pkg/config/v1beta1/defaults.go",
	"pkg/config/v1beta1/doc.go",
	"pkg/config/v1beta1/register.go",
	"pkg/config/v1beta1/types.go",
	"pkg/config/v1beta1/zz_generated.conversion.go",
	"pkg/config/v1beta1/zz_generated.deepcopy.go",
	"pkg/config/validation/doc.go",
	"pkg/config/validation/validation.go",
	"pkg/config/zz_generated.deepcopy.go",
}

// operatorUtilFiles lists the controller-manager template files shared as-is
// (internal/pkg/util: clientcmd, kube, ratelimiter, tracing, validation, known).
var operatorUtilFiles = []string{
	"internal/pkg/known/known.go",
	"internal/pkg/util/clientcmd/clientcmd.go",
	"internal/pkg/util/kube/doc.go",
	"internal/pkg/util/kube/kube.go",
	"internal/pkg/util/kube/README.md",
	"internal/pkg/util/kube/restconfig.go",
	"internal/pkg/util/ratelimiter/doc.go",
	"internal/pkg/util/ratelimiter/ratelimiter.go",
	"internal/pkg/util/tracing/tracing.go",
	"internal/pkg/util/validation/doc.go",
	"internal/pkg/util/validation/name.go",
	"internal/pkg/util/validation/reflect.go",
	"internal/pkg/util/validation/url.go",
	"internal/pkg/util/validation/validation.go",
}
