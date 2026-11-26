package types

import (
	"path/filepath"
)

// ControllerManager describes a kube-controller-manager style aggregation
// component to generate. The generated project mirrors
// onexstack/onex/cmd/onex-controller-manager: it aggregates a set of controllers
// (each enabled/disabled through the --controllers flag) plus the built-in
// garbage-collector, namespaced-resource-deleter and clusterrole-aggregation
// controllers.
type ControllerManager struct {
	// BinaryName is the CLI binary name (e.g., "mb-controller-manager").
	BinaryName string `yaml:"binaryName"`
	// Domain is the config group suffix (e.g., "onex.io" → group
	// "onexcontrollermanager.config.onex.io").
	Domain string `yaml:"domain,omitempty"`
	// APIVersion is the default version for watched CRD groups (default "v1beta1").
	APIVersion string `yaml:"apiVersion,omitempty"`

	// Controller holds the per-controller metadata during "create controller"
	// rendering (not serialized).
	Controller *ControllerGen `yaml:"-"`

	// Controllers lists the controllers generated into this controller-manager.
	// It is persisted so subsequent "create controller" runs can re-render the
	// wiring (app/controllers.go + app/scheme.go).
	Controllers []*ControllerGen `yaml:"controllers,omitempty"`
}

// Complete populates derived fields and sensible defaults.
func (c *ControllerManager) Complete(proj *Project) *ControllerManager {
	if c.Domain == "" {
		c.Domain = "onex.io"
	}
	if c.APIVersion == "" {
		c.APIVersion = "v1beta1"
	}

	// Normalize controllers declared by "kind" in project.yaml into full metadata.
	for i, cg := range c.Controllers {
		if cg == nil || cg.Kind == "" {
			continue
		}
		if cg.Version == "" {
			cg.Version = c.APIVersion
		}
		c.Controllers[i] = prepareControllerMetadata(c.GroupName(cg.Group), cg.Group, cg.Version, cg.Kind, cg.ClusterScoped, cg.StatusConditions)
	}

	return c
}

// CmdDir returns the command directory for the binary: cmd/<binary>.
func (c *ControllerManager) CmdDir() string {
	return filepath.Join("cmd", c.BinaryName)
}

// GroupName returns the fully-qualified API group name for the given short group,
// e.g. GroupName("apps") -> "apps.onex.io".
func (c *ControllerManager) GroupName(group string) string {
	return group + "." + c.Domain
}

// ConfigGroupName returns the component-config API group name, e.g.
// "onexcontrollermanager.config.onex.io".
func (c *ControllerManager) ConfigGroupName() string {
	return "onexcontrollermanager.config." + c.Domain
}

// PrepareControllerMetadata builds per-controller metadata for a single kind under
// the given group/version and stores it on c.Controller for template rendering.
func (c *ControllerManager) PrepareControllerMetadata(group, version, kind string, clusterScoped, statusConditions bool) {
	c.Controller = prepareControllerMetadata(c.GroupName(group), group, version, kind, clusterScoped, statusConditions)
}

// GetClients returns the client kinds configured for this component.
// ControllerManager has no typed-client concept; retained for interface symmetry.
func (c *ControllerManager) GetClients() []string {
	return nil
}

// WatchedVersion is a distinct (group, version) pair watched by one or more
// controllers. Used to render the manager's scheme registration.
type WatchedVersion struct {
	Group    string
	Version  string
	PkgAlias string
}

// WatchedVersions returns the distinct (group, version) pairs across all
// controllers, in stable order, for scheme registration.
func (c *ControllerManager) WatchedVersions() []*WatchedVersion {
	seen := map[string]bool{}
	var out []*WatchedVersion
	for _, cg := range c.Controllers {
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

// Pairs returns a map of destination relative paths to template paths for the
// static controller-manager scaffolding (cmd wiring, component config, built-in
// controllers, shared util packages). Per-controller code (internal/controller/<group>/<kind>)
// is added by the "create controller" command.
func (c *ControllerManager) Pairs() map[string]string {
	pairs := map[string]string{}
	add := func(dst, tpl string) {
		pairs[dst] = tpl
	}

	tpl := "/project/controllermanager"

	// Module (shared with declserver: same superset go.mod/go.sum).
	add("go.mod", "/project/declserver/go.mod")
	add("go.sum", "/project/declserver/go.sum")

	// cmd wiring.
	add(filepath.Join(c.CmdDir(), "main.go"), tpl+"/cmd/main.go")
	add(filepath.Join(c.CmdDir(), "names", "controller_names.go"), tpl+"/cmd/names/controller_names.go")
	add(filepath.Join(c.CmdDir(), "app", "controllermanager.go"), tpl+"/cmd/app/controllermanager.go")
	add(filepath.Join(c.CmdDir(), "app", "core.go"), tpl+"/cmd/app/core.go")
	add(filepath.Join(c.CmdDir(), "app", "clusterroleaggregation.go"), tpl+"/cmd/app/clusterroleaggregation.go")
	add(filepath.Join(c.CmdDir(), "app", "controllers.go"), tpl+"/cmd/app/controllers.go")
	add(filepath.Join(c.CmdDir(), "app", "scheme.go"), tpl+"/cmd/app/scheme.go")
	add(filepath.Join(c.CmdDir(), "app", "options", "options.go"), tpl+"/cmd/app/options/options.go")
	add(filepath.Join(c.CmdDir(), "app", "options", "configfile.go"), tpl+"/cmd/app/options/configfile.go")
	add(filepath.Join(c.CmdDir(), "app", "config", "config.go"), tpl+"/cmd/app/config/config.go")

	// Shared controller helpers. The reconciler template imports this package,
	// so every project with a generated controller needs it.
	add(filepath.Join("internal/controller/support/status.go"), "/project/controller/support/status.go")

	// The remaining files mirror the template tree 1:1.
	for _, rel := range controllerManagerStaticFiles {
		add(rel, tpl+"/"+rel)
	}

	return pairs
}

// controllerManagerStaticFiles lists the template files whose destination path
// equals the template path (everything except cmd/ and the shared module/staging).
var controllerManagerStaticFiles = []string{
	"internal/controller/apis/config/doc.go",
	"internal/controller/apis/config/latest/latest.go",
	"internal/controller/apis/config/register.go",
	"internal/controller/apis/config/scheme/scheme.go",
	"internal/controller/apis/config/types.go",
	"internal/controller/apis/config/v1beta1/defaults.go",
	"internal/controller/apis/config/v1beta1/doc.go",
	"internal/controller/apis/config/v1beta1/register.go",
	"internal/controller/apis/config/v1beta1/types.go",
	"internal/controller/apis/config/v1beta1/zz_generated.conversion.go",
	"internal/controller/apis/config/v1beta1/zz_generated.deepcopy.go",
	"internal/controller/apis/config/v1beta1/zz_generated.defaults.go",
	"internal/controller/apis/config/validation/validation.go",
	"internal/controller/apis/config/zz_generated.deepcopy.go",
	"internal/controller/names/names.go",
	"internal/controller/namespace/controller.go",
	"internal/controller/namespace/namespace_status_condition_utils.go",
	"internal/pkg/known/known.go",
	"internal/pkg/util/clientcmd/clientcmd.go",
	"internal/pkg/util/kube/doc.go",
	"internal/pkg/util/kube/kube.go",
	"internal/pkg/util/kube/restconfig.go",
	"internal/pkg/util/ratelimiter/doc.go",
	"internal/pkg/util/ratelimiter/ratelimiter.go",
	"internal/pkg/util/tracing/tracing.go",
	"internal/pkg/util/validation/doc.go",
	"internal/pkg/util/validation/name.go",
	"internal/pkg/util/validation/reflect.go",
	"internal/pkg/util/validation/url.go",
	"internal/pkg/util/validation/validation.go",
	"pkg/config/doc.go",
	"pkg/config/options/doc.go",
	"pkg/config/options/garbagecollectorcontroller.go",
	"pkg/config/options/generic.go",
	"pkg/config/options/mysql.go",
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
	"pkg/record/doc.go",
	"pkg/record/recorder.go",
}
