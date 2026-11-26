package types

import (
	"strings"

	"github.com/duke-git/lancet/v2/strutil"
	"github.com/gobuffalo/flect"
)

// ControllerGen captures naming metadata for a single controller generated under
// a controller-manager project. It describes the resource kind the controller
// watches — the exact same kind that "harness create crd" generates into
// pkg/apis/<group>/<version> (so a controller always watches a type that lives
// in the same location every resource scaffold writes to).
type ControllerGen struct {
	// Group is the short API group name (e.g., "apps").
	Group string `yaml:"group"`
	// GroupName is the fully-qualified group (e.g., "apps.onex.io").
	GroupName string `yaml:"groupName"`
	// Version is the API version (e.g., "v1beta1").
	Version string `yaml:"version"`
	// Kind is the raw resource kind (e.g., "miner"). It is only used as a YAML
	// input convenience; Complete() derives the REST naming variants from it.
	Kind string `yaml:"kind,omitempty"`
	// ClusterScoped must match the watched CRD's scope. A cluster-scoped
	// owner cannot own namespaced objects, so the reconciler skips Owns(...).
	ClusterScoped bool `yaml:"clusterScoped,omitempty"`
	// StatusConditions reports whether the watched type's status carries
	// []metav1.Condition. Newly generated types do; types scaffolded by an
	// older harness do not, and the reconciler must not write fields that do
	// not exist.
	StatusConditions bool `yaml:"statusConditions,omitempty"`
	// REST holds the singular/plural naming variants for the kind.
	REST `yaml:",inline"`
}

// prepareControllerMetadata builds a ControllerGen from the given group, version
// and kind. It mirrors prepareCRDMetadata's naming algorithm so the watched type
// identifiers are byte-for-byte identical to those produced by "harness create crd".
func prepareControllerMetadata(groupName, group, version, kind string, clusterScoped, statusConditions bool) *ControllerGen {
	kind = strings.ReplaceAll(strings.ReplaceAll(kind, "/", "_"), "-", "_")

	return &ControllerGen{
		Group:            group,
		GroupName:        groupName,
		Version:          version,
		ClusterScoped:    clusterScoped,
		StatusConditions: statusConditions,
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

// ControllerName returns the canonical controller name derived from the kind,
// e.g. "miner" -> "miner-controller".
func (c *ControllerGen) ControllerName() string {
	return c.SingularLower + "-controller"
}

// Alias returns the short controller alias, e.g. "miner".
func (c *ControllerGen) Alias() string {
	return c.SingularLower
}

// PkgDir returns the generated controller package directory:
// internal/controller/<group>/<kind>.
func (c *ControllerGen) PkgDir() string {
	return "internal/controller/" + c.Group + "/" + c.SingularLower
}

// PkgAlias returns a valid Go import alias for the watched versioned type
// package pkg/apis/<group>/<version> (e.g. group "apps" + version "v1beta1"
// -> "appsv1beta1").
func (c *ControllerGen) PkgAlias() string {
	return packageAlias(c.Group, c.Version)
}

// ControllerPkgAlias returns a valid Go import alias for the generated controller
// package internal/controller/<group>/<kind> (e.g. "appsminer").
func (c *ControllerGen) ControllerPkgAlias() string {
	return packageAlias(c.Group, c.SingularLower)
}

// packageAlias builds a valid Go identifier from the given parts by
// lower-casing and stripping any runes that are not letters or digits.
func packageAlias(parts ...string) string {
	var sb strings.Builder
	for _, p := range parts {
		sb.WriteString(p)
	}
	raw := strings.ToLower(sb.String())
	var out strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			out.WriteRune(r)
		}
	}
	s := out.String()
	if s == "" {
		return "v"
	}
	if s[0] >= '0' && s[0] <= '9' {
		return "v" + s
	}
	return s
}
