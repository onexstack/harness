package types

import "github.com/gobuffalo/flect"

// CollectionKind returns the kind used for collection (batch) operations.
//
// flect keeps invariant nouns unchanged (e.g. "media" -> "media", "series" ->
// "series"), so a naive plural would produce the same identifier as the
// singular kind. Generated constructs such as "DeleteMediaRequest" would then
// be emitted twice and fail to compile (protoc: "already defined"). In that
// case fall back to "<Kind>Collection" to keep the two variants distinct.
func CollectionKind(kind string) string {
	if kind == "" {
		return ""
	}

	plural := flect.Pluralize(kind)
	if plural == kind {
		return kind + "Collection"
	}

	return plural
}

// CollectionName returns the identifier suffix used for collection operations
// on the resource, mirroring CollectionKind for REST metadata. It is exposed as
// a method so templates can use it directly, e.g.
// "Delete{{.Web.R.CollectionName}}Request".
func (r REST) CollectionName() string {
	if r.PluralName != "" && r.PluralName != r.SingularName {
		return r.PluralName
	}
	if r.SingularName == "" {
		return ""
	}

	return r.SingularName + "Collection"
}
