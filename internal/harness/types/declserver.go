package types

import (
	"path/filepath"
	"sort"
)

// GroupVersion is one API group/version pair served by a declserver.
type GroupVersion struct {
	Group   string
	Version string
}

// DeclServer describes a declarative (kube-apiserver style) API server component
// to generate. The generated project mirrors onexstack/onex/cmd/onex-apiserver,
// splitting the implementation into internal/apiserver, internal/controlplane and
// internal/webhooks.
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
		d.Resources[i] = prepareCRDMetadata(d.GroupName(r.Group), r.Group, r.Version, r.Kind)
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
func (d *DeclServer) PrepareCRDMetadata(group, version, kind string) {
	d.CRD = prepareCRDMetadata(d.GroupName(group), group, version, kind)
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
	add(filepath.Join(cmd, "app/aggregator.go"), tpl+"/cmd/app/aggregator.go")
	add(filepath.Join(cmd, "app/options/options.go"), tpl+"/cmd/app/options/options.go")
	add(filepath.Join(cmd, "app/options/globalflags.go"), tpl+"/cmd/app/options/globalflags.go")
	add(filepath.Join(cmd, "app/options/validation.go"), tpl+"/cmd/app/options/validation.go")
	add(filepath.Join(cmd, "app/options/completion.go"), tpl+"/cmd/app/options/completion.go")

	// Generic controlplane (fork of k8s pkg/controlplane).
	addControlplaneFiles(add, tpl)

	// Legacy k8s built-in REST providers.
	addRegistryFiles(add, tpl)

	// Shared internal/pkg used by the controlplane/app.
	add(filepath.Join("internal/pkg/options/doc.go"), tpl+"/internal/pkg/options/doc.go")
	add(filepath.Join("internal/pkg/options/recommended.go"), tpl+"/internal/pkg/options/recommended.go")

	// Storage factory + RESTStorageProvider interface.
	add(filepath.Join("pkg/apiserver/storage/storage.go"), tpl+"/pkg/apiserver/storage/storage.go")
	add(filepath.Join("pkg/apiserver/storage/doc.go"), tpl+"/pkg/apiserver/storage/doc.go")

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

// addControlplaneFiles registers the generic controlplane templates.
func addControlplaneFiles(add func(dst, tpl string), tpl string) {
	base := tpl + "/internal/controlplane"
	files := []string{
		"doc.go",
		"import_known_versions.go",
		"instance.go",
		"scheme.go",
		"apiserver/apiextensions.go",
		"apiserver/authorizer.go",
		"apiserver/config.go",
		"apiserver/options/options.go",
		"apiserver/options/plugins.go",
		"apiserver/options/validation.go",
	}
	for _, f := range files {
		add(filepath.Join("internal/controlplane", f), base+"/"+f)
	}
}

// addRegistryFiles registers the legacy k8s built-in REST provider templates.
func addRegistryFiles(add func(dst, tpl string), tpl string) {
	base := tpl + "/internal/registry"
	files := []string{
		"core/rest/doc.go",
		"core/rest/storage_core.go",
	}
	for _, f := range files {
		add(filepath.Join("internal/registry", f), base+"/"+f)
	}
}
