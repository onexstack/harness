package types

import (
	"fmt"
	"path/filepath"
	"sort"
)

// GroupVersion is one API group/version pair served by a declserver.
type GroupVersion struct {
	Group   string
	Version string
}

// DeclServer describes a declarative (kube-apiserver style) API server component
// to generate. The generated project mirrors the upstream generic control plane
// sample (k8s.io/kubernetes/pkg/controlplane/apiserver/samples/generic): the
// generic control plane itself is imported from k8s.io/kubernetes, while
// internal/apiserver and internal/webhooks hold the project-specific API surface.
type DeclServer struct {
	// BinaryName is the CLI binary name (e.g., "sre-apiserver").
	BinaryName string `yaml:"binaryName"`
	// Domain is the API group suffix (e.g., "onex.io" → group "apps.onex.io").
	Domain string `yaml:"domain"`
	// EtcdPrefix is the storage prefix in etcd (default "/registry/<domain>").
	EtcdPrefix string `yaml:"etcdPrefix,omitempty"`
	// APIVersion is the default version for generated CRD groups (default "v1beta1").
	APIVersion string `yaml:"apiVersion,omitempty"`

	// Computed/derived fields (not serialized).
	ServerGen `yaml:"-"`
	// CRD holds the per-resource metadata during "create crd" rendering.
	CRD *CRDGen `yaml:"-"`

	// Resources lists the REST resources (CRDs) generated into this declserver.
	// It is persisted so subsequent "create crd" runs can re-render the wiring.
	Resources []*CRDGen `yaml:"resources,omitempty"`
	// SchemeResources is the project-wide union of declserver and operator
	// resources. Scheme-level files (register.go and the zz_generated seeds)
	// must list every kind that lives in pkg/apis/<group>/<version>, no matter
	// which component declared it. Not persisted.
	SchemeResources []*CRDGen `yaml:"-"`
}

// Complete populates derived fields and sensible defaults.
func (d *DeclServer) Complete(proj *Project) *DeclServer {
	d.ServerGen = NewServerGen(proj, d.BinaryName)

	if d.Domain == "" {
		d.Domain = "onex.io"
	}
	if d.EtcdPrefix == "" {
		d.EtcdPrefix = "/registry/" + d.Domain
	}
	if d.APIVersion == "" {
		d.APIVersion = "v1beta1"
	}

	// Normalize resources declared by "kind" in project.yaml into full REST metadata.
	for i, r := range d.Resources {
		if r == nil || r.Kind == "" {
			continue
		}
		if r.Version == "" {
			r.Version = d.APIVersion
		}
		rebuilt := prepareCRDMetadata(d.GroupName(r.Group), r.Group, r.Version, r.Kind, r.ClusterScoped)
		// prepareCRDMetadata only derives naming; carry the flags declared in
		// project.yaml across the rebuild.
		rebuilt.Deprecated = r.Deprecated
		rebuilt.DeprecationWarning = r.DeprecationWarning
		d.Resources[i] = rebuilt
	}

	return d
}

// GroupVersions returns the distinct group/version pairs of this server's
// resources, sorted by group. The apiserver registers one REST storage provider
// and one etcd codec version per group, not per resource, so the wiring must be
// deduplicated or every additional CRD repeats its group in apiserver.go.
func (d *DeclServer) GroupVersions() []GroupVersion {
	seen := make(map[GroupVersion]struct{}, len(d.Resources))
	out := make([]GroupVersion, 0, len(d.Resources))
	for _, r := range d.Resources {
		if r == nil {
			continue
		}
		gv := GroupVersion{Group: r.Group, Version: r.Version}
		if gv.Version == "" {
			gv.Version = d.APIVersion
		}
		if _, ok := seen[gv]; ok {
			continue
		}
		seen[gv] = struct{}{}
		out = append(out, gv)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group == out[j].Group {
			return out[i].Version < out[j].Version
		}
		return out[i].Group < out[j].Group
	})
	return out
}

// DeprecatedResource is one entry of the generated deprecation rule table.
type DeprecatedResource struct {
	GroupName   string
	Version     string
	PluralLower string
	Warning     string
}

// DeprecatedResources returns the resources scaffolded with --deprecated.
func (d *DeclServer) DeprecatedResources() []DeprecatedResource {
	out := make([]DeprecatedResource, 0, len(d.Resources))
	for _, r := range d.Resources {
		if r == nil || !r.Deprecated {
			continue
		}
		warning := r.DeprecationWarning
		if warning == "" {
			warning = fmt.Sprintf("%s %s is deprecated", r.GroupName, r.Version)
		}
		out = append(out, DeprecatedResource{
			GroupName:   r.GroupName,
			Version:     r.Version,
			PluralLower: r.PluralLower,
			Warning:     warning,
		})
	}
	return out
}

// FindResource returns the registered resource matching group/version/plural,
// or nil. It lets commands detect re-runs and scope conflicts.
func (d *DeclServer) FindResource(group, version, plural string) *CRDGen {
	for _, r := range d.Resources {
		if r == nil {
			continue
		}
		if r.Group == group && r.Version == version && r.PluralLower == plural {
			return r
		}
	}
	return nil
}

// FindResourceByKind returns the registered resource for the given kind, or
// nil. Kind is not persisted, so it derives the plural from the same naming
// algorithm used when the resource was scaffolded.
func (d *DeclServer) FindResourceByKind(group, version, kind string) *CRDGen {
	probe := prepareCRDMetadata(d.GroupName(group), group, version, kind, false)
	return d.FindResource(group, version, probe.PluralLower)
}

// UpsertResource replaces the registered resource with the same
// group/version/plural, or appends it. Re-running "create crd" must never leave
// two entries for one kind: register.go and the REST storage provider re-render
// the full list, so a duplicate emits the same import and storage twice.
func (d *DeclServer) UpsertResource(r *CRDGen) {
	for i, existing := range d.Resources {
		if existing == nil {
			continue
		}
		if existing.Group == r.Group && existing.Version == r.Version && existing.PluralLower == r.PluralLower {
			d.Resources[i] = r
			return
		}
	}
	d.Resources = append(d.Resources, r)
}

// CmdDir returns the command directory for the binary: cmd/<binary>.
func (d *DeclServer) CmdDir() string {
	return filepath.Join("cmd", d.BinaryName)
}

// GroupName returns the fully-qualified API group name for the given short group.
// e.g. GroupName("apps") -> "apps.onex.io".
func (d *DeclServer) GroupName(group string) string {
	return group + "." + d.Domain
}

// PrepareCRDMetadata builds per-resource metadata for a single kind under the
// given group/version and stores it on d.CRD for template rendering.
func (d *DeclServer) PrepareCRDMetadata(group, version, kind string, clusterScoped bool) {
	d.CRD = prepareCRDMetadata(d.GroupName(group), group, version, kind, clusterScoped)
}

// GetClients returns the client kinds configured for this component.
// DeclServer has no typed-client concept; retained for interface symmetry.
func (d *DeclServer) GetClients() []string {
	return nil
}

// Pairs returns a map of destination relative paths to template paths for the
// static declarative-apiserver scaffolding (controlplane, registry, storage,
// webhooks, cmd wiring, go.mod).
//
// Per-resource code (pkg/apis, internal/apiserver/registry, pkg/generated) is NOT
// emitted here; it is added by the "create crd" command.
func (d *DeclServer) Pairs() map[string]string {
	pairs := map[string]string{}
	add := func(dst, tpl string) {
		pairs[dst] = tpl
	}

	tpl := "/project/declserver"

	// Module (superset kube-apiserver go.mod + go.sum, shared with the
	// controller-manager and operator).
	add("go.mod", tpl+"/go.mod")
	add("go.sum", tpl+"/go.sum")

	// Command wiring (thin main + app options/server).
	cmd := d.CmdDir()
	add(filepath.Join(cmd, "apiserver.go"), tpl+"/cmd/apiserver.go")
	add(filepath.Join(cmd, "import_known_versions.go"), tpl+"/cmd/import_known_versions.go")
	add(filepath.Join(cmd, "app/config.go"), tpl+"/cmd/app/config.go")
	add(filepath.Join(cmd, "app/server.go"), tpl+"/cmd/app/server.go")
	add(filepath.Join(cmd, "app/options/options.go"), tpl+"/cmd/app/options/options.go")
	add(filepath.Join(cmd, "app/options/admission.go"), tpl+"/cmd/app/options/admission.go")
	add(filepath.Join(cmd, "app/options/serviceaccounts.go"), tpl+"/cmd/app/options/serviceaccounts.go")
	add(filepath.Join(cmd, "app/deprecation.go"), tpl+"/cmd/app/deprecation.go")
	add(filepath.Join(cmd, "app/deprecation_rules.go"), tpl+"/cmd/app/deprecation_rules.go")

	// Placeholders filled by "create crd".
	add(filepath.Join("internal/apiserver/doc.go"), tpl+"/internal/apiserver/doc.go")
	add(filepath.Join("internal/webhooks/doc.go"), tpl+"/internal/webhooks/doc.go")
	add(filepath.Join("pkg/apis/doc.go"), tpl+"/pkg/apis/doc.go")

	// OpenAPI definitions stub (regenerated by make gen-k8s / openapi-gen) and
	// the hand-maintained wrapper that layers it over the built-in Kubernetes
	// definitions. cmd/<binary>/apiserver.go calls the wrapper, so both files
	// are required for the project to build.
	add(filepath.Join("pkg/generated/openapi/zz_generated.openapi.go"), tpl+"/pkg/generated/openapi/zz_generated.openapi.go")
	add(filepath.Join("pkg/generated/openapi/openapi.go"), tpl+"/pkg/generated/openapi/openapi.go")

	// Codegen regeneration script (run via `make gen-k8s`).
	add(filepath.Join("scripts/update-codegen.sh"), tpl+"/scripts/update-codegen.sh")
	add(filepath.Join("scripts/make-rules/generate-k8s.mk"), tpl+"/scripts/make-rules/generate-k8s.mk")
	add(filepath.Join("scripts/boilerplate/boilerplate.go.txt"), tpl+"/scripts/boilerplate/boilerplate.go.txt")

	return pairs
}
