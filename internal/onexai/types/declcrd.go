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
	// REST holds the singular/plural naming variants for the kind.
	REST `yaml:",inline"`
}

// prepareCRDMetadata builds a CRDGen from the given group, version and kind.
// kind may be "miner" or a snake_case path such as "miner_set".
func prepareCRDMetadata(groupName, group, version, kind string) *CRDGen {
	kind = strings.ReplaceAll(strings.ReplaceAll(kind, "/", "_"), "-", "_")

	return &CRDGen{
		Group:     group,
		GroupName: groupName,
		Version:   version,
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
