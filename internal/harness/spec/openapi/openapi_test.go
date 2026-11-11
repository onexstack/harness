package openapi

import (
	"testing"

	"github.com/onexstack/onexstack/pkg/ptr"

	"code.feizaonet.com/ai/harness/internal/harness/spec"
)

func TestParsePetStore(t *testing.T) {
	s, err := Parse("testdata/petstore.yaml")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(s.Resources) != 1 {
		t.Fatalf("len(Resources) = %d, want 1", len(s.Resources))
	}

	r := s.Resources[0]
	if r.Name != "Pet" {
		t.Errorf("Name = %q, want %q", r.Name, "Pet")
	}
	if r.PluralName != "Pets" {
		t.Errorf("PluralName = %q, want %q", r.PluralName, "Pets")
	}
	if r.Lower != "pet" {
		t.Errorf("Lower = %q, want %q", r.Lower, "pet")
	}

	fields := fieldMap(r.Fields)

	// name: required + maxLength
	name, ok := fields["name"]
	if !ok {
		t.Fatal("missing field 'name'")
	}
	if !name.Required {
		t.Error("name.Required = false, want true")
	}
	if !ptr.EqualTo(name.MaxLength, 100) {
		t.Errorf("name.MaxLength = %v, want 100", name.MaxLength)
	}
	if name.Type.Go != "string" {
		t.Errorf("name.Type.Go = %q, want string", name.Type.Go)
	}

	// status: enum
	status, ok := fields["status"]
	if !ok {
		t.Fatal("missing field 'status'")
	}
	if status.Kind != spec.KindEnum {
		t.Errorf("status.Kind = %v, want KindEnum", status.Kind)
	}
	if len(status.Enum) != 3 {
		t.Errorf("status.Enum = %v, want 3 values", status.Enum)
	}

	// tags: array of string
	tags, ok := fields["tags"]
	if !ok {
		t.Fatal("missing field 'tags'")
	}
	if !tags.IsArray {
		t.Error("tags.IsArray = false, want true")
	}
	if tags.GoType() != "[]string" {
		t.Errorf("tags.GoType() = %q, want []string", tags.GoType())
	}

	// address: nested object
	addr, ok := fields["address"]
	if !ok {
		t.Fatal("missing field 'address'")
	}
	if addr.Kind != spec.KindObject {
		t.Errorf("address.Kind = %v, want KindObject", addr.Kind)
	}
	if len(addr.Fields) != 2 {
		t.Errorf("len(address.Fields) = %d, want 2", len(addr.Fields))
	}

	// id / createdAt / updatedAt are system fields and must be dropped from the
	// user fields (they are injected by the templates as <Resource>ID/CreatedAt/UpdatedAt).
	for _, sys := range []string{"id", "createdAt", "updatedAt"} {
		if _, ok := fields[sys]; ok {
			t.Errorf("system field %q should be filtered from user fields", sys)
		}
	}

	// operations
	if len(r.Operations) != 5 {
		t.Fatalf("len(Operations) = %d, want 5", len(r.Operations))
	}
	ops := opMap(r.Operations)
	for _, want := range []string{"ListPets", "CreatePet", "GetPetById", "DeletePet", "AdoptPet"} {
		if _, ok := ops[want]; !ok {
			t.Errorf("missing operation %q (have %v)", want, keys(ops))
		}
	}

	// AdoptPet is a non-CRUD (custom) operation -> Expansion.
	if ops["AdoptPet"].Kind != spec.OpCustom {
		t.Errorf("AdoptPet.Kind = %v, want OpCustom", ops["AdoptPet"].Kind)
	}
	if len(r.ExpansionOperations()) != 1 {
		t.Errorf("ExpansionOperations() = %d, want 1", len(r.ExpansionOperations()))
	}
	if len(r.CRUDOperations()) != 4 {
		t.Errorf("CRUDOperations() = %d, want 4", len(r.CRUDOperations()))
	}

	// getPetById has a path param
	get := ops["GetPetById"]
	if !get.HasPathParams() {
		t.Error("GetPetById.HasPathParams() = false, want true")
	}

	// createPet has a body + request schema with the NewPet fields
	create := ops["CreatePet"]
	if !create.HasBody {
		t.Error("CreatePet.HasBody = false, want true")
	}
	if create.Request == nil || len(create.Request.Fields) == 0 {
		t.Error("CreatePet.Request has no fields")
	}
}

func fieldMap(fields []*spec.SpecField) map[string]*spec.SpecField {
	m := make(map[string]*spec.SpecField, len(fields))
	for _, f := range fields {
		m[f.JSONName] = f
	}
	return m
}

func opMap(ops []*spec.SpecOperation) map[string]*spec.SpecOperation {
	m := make(map[string]*spec.SpecOperation, len(ops))
	for _, o := range ops {
		m[o.Name] = o
	}
	return m
}

func keys(m map[string]*spec.SpecOperation) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
