package types

import "testing"

func TestCollectionKind(t *testing.T) {
	tests := []struct {
		name string
		kind string
		want string
	}{
		{name: "regular plural", kind: "Post", want: "Posts"},
		{name: "regular plural after y", kind: "Category", want: "Categories"},
		{name: "invariant media", kind: "Media", want: "MediaCollection"},
		{name: "invariant series", kind: "Series", want: "SeriesCollection"},
		{name: "invariant species", kind: "Species", want: "SpeciesCollection"},
		{name: "empty kind", kind: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CollectionKind(tc.kind); got != tc.want {
				t.Errorf("CollectionKind(%q) = %q, want %q", tc.kind, got, tc.want)
			}
		})
	}
}

func TestRESTCollectionName(t *testing.T) {
	tests := []struct {
		name string
		rest REST
		want string
	}{
		{
			name: "regular plural",
			rest: REST{SingularName: "Post", PluralName: "Posts"},
			want: "Posts",
		},
		{
			name: "invariant plural",
			rest: REST{SingularName: "Media", PluralName: "Media"},
			want: "MediaCollection",
		},
		{
			name: "missing plural falls back to collection",
			rest: REST{SingularName: "Media"},
			want: "MediaCollection",
		},
		{
			name: "empty",
			rest: REST{},
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rest.CollectionName(); got != tc.want {
				t.Errorf("CollectionName() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPrepareRESTMetadataInvariantPlural(t *testing.T) {
	r := prepareRESTMetadata("v1", "media")
	if r.SingularName != "Media" || r.PluralName != "Media" {
		t.Fatalf("unexpected names: singular=%q plural=%q", r.SingularName, r.PluralName)
	}
	// The REST path stays "/media"; only generated identifiers need the suffix.
	if r.PluralLower != "media" {
		t.Errorf("PluralLower = %q, want media", r.PluralLower)
	}
	if got := r.REST.CollectionName(); got != "MediaCollection" {
		t.Errorf("CollectionName() = %q, want MediaCollection", got)
	}
}
