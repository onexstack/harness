package types

import (
	"strings"

	"github.com/duke-git/lancet/v2/strutil"
	"github.com/gobuffalo/flect"
)

// CRDGen captures naming metadata for generating a single declarative REST
// resource (CRD) inside a declserver project.
type CRDGen struct {
	// Group is the short API group name (e.g., "apps").
	Group string `yaml:"group"`
	// GroupName is the fully-qualified group (e.g., "apps.onex.io").
	GroupName string `yaml:"groupName"`
	// Version is the API version (e.g., "v1beta1").
	Version string `yaml:"version"`
	// Kind is the raw resource kind (e.g., "miner"). It is only used as a YAML
	// input convenience; Complete() derives the REST naming variants from it.
	Kind string `yaml:"kind,omitempty"`
	// ClusterScoped serves the resource at /apis/<group>/<version>/<plural>
	// instead of under /namespaces/<ns>. It maps to rest.Scoper and the
	// +genclient:nonNamespaced marker, exactly like a cluster-scoped built-in.
	ClusterScoped bool `yaml:"clusterScoped,omitempty"`
	// Deprecated marks the resource as deprecated so the generated server can
	// attach an HTTP Warning header to its requests.
	Deprecated bool `yaml:"deprecated,omitempty"`
	// DeprecationWarning is the message carried in that header.
	DeprecationWarning string `yaml:"deprecationWarning,omitempty"`
	// REST holds the singular/plural naming variants for the kind.
	REST `yaml:",inline"`
}

// KindNaming returns the singular/plural naming variants for a raw kind, using
// the same algorithm as every scaffolded resource. Commands use it to locate
// files (pkg/apis/<group>/<version>/<singular>_types.go) before the metadata for
// that kind exists anywhere.
func KindNaming(kind string) REST {
	return prepareCRDMetadata("", "", "", kind, false).REST
}

// prepareCRDMetadata builds a CRDGen from the given group, version and kind.
// kind may be "miner" or a snake_case path such as "miner_set".
func prepareCRDMetadata(groupName, group, version, kind string, clusterScoped bool) *CRDGen {
	kind = strings.ReplaceAll(strings.ReplaceAll(kind, "/", "_"), "-", "_")

	return &CRDGen{
		Group:         group,
		GroupName:     groupName,
		Version:       version,
		ClusterScoped: clusterScoped,
		REST: REST{
			SingularName:       strutil.UpperFirst(strutil.CamelCase(kind)),
			SingularLowerFirst: strutil.CamelCase(kind),
			SingularLower:      strings.ToLower(strutil.CamelCase(kind)),
			PluralName:         flect.Pluralize(strutil.UpperFirst(strutil.CamelCase(kind))),
			PluralLowerFirst:   flect.Pluralize(strutil.CamelCase(kind)),
			PluralLower:        strings.ToLower(flect.Pluralize(strutil.CamelCase(kind))),
		},
	}
}
