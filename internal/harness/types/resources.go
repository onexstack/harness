package types

// AllCRDResources returns the deduplicated union of every CRD declared by the
// project's declservers and operators.
//
// Declserver and operator resources share the same Go packages
// (pkg/apis/<group>/<version>), so the scheme-level files — register.go,
// zz_generated.deepcopy.go, zz_generated.conversion.go — must list every kind
// of the group regardless of which component declared it. Rendering them from a
// single component's resource list silently drops the other component's kinds
// and breaks the build.
func (p *Project) AllCRDResources() []*CRDGen {
	seen := make(map[string]struct{})
	var out []*CRDGen

	add := func(r *CRDGen) {
		if r == nil {
			return
		}
		key := r.Group + "/" + r.Version + "/" + r.PluralLower
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, r)
	}

	for _, ds := range p.DeclServers {
		for _, r := range ds.Resources {
			add(r)
		}
	}
	for _, op := range p.Operators {
		for _, r := range op.Resources {
			add(r)
		}
	}

	return out
}
